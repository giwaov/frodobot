#include "ntp_sync.h"
#include "protocol.h"
#include <iostream>
#include <cstring>
#include <ctime>
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <unistd.h>
#include <sys/time.h>
#include <netdb.h>

namespace survive_server {

// NTP epoch offset (1900-01-01 to 1970-01-01)
static const uint64_t NTP_EPOCH_OFFSET = 2208988800ULL;

NTPSync::NTPSync()
    : offset_ms_(0.0)
    , rtt_ms_(0.0) {
}

NTPSync::~NTPSync() {
}

static uint64_t get_timestamp_us() {
    struct timeval tv;
    gettimeofday(&tv, nullptr);
    return (uint64_t)tv.tv_sec * 1000000ULL + tv.tv_usec;
}

static void convert_to_ntp_time(uint64_t us, uint32_t& sec, uint32_t& frac) {
    uint64_t sec64 = us / 1000000ULL;
    uint64_t usec = us % 1000000ULL;

    sec = (uint32_t)(sec64 + NTP_EPOCH_OFFSET);
    frac = (uint32_t)((usec * 4294967296ULL) / 1000000ULL);
}

static uint64_t convert_from_ntp_time(uint32_t sec, uint32_t frac) {
    uint64_t sec64 = (uint64_t)sec - NTP_EPOCH_OFFSET;
    uint64_t usec = ((uint64_t)frac * 1000000ULL) / 4294967296ULL;
    return sec64 * 1000000ULL + usec;
}

bool NTPSync::sync_with_client(const std::string& client_addr, int max_attempts) {
    std::cout << "Starting NTP time sync with " << client_addr << std::endl;

    bool success = false;
    for (int attempt = 1; attempt <= max_attempts; attempt++) {
        std::cout << "  Attempt " << attempt << "/" << max_attempts << "..." << std::endl;

        if (sync_once(client_addr)) {
            std::cout << "  ✓ Sync successful: offset=" << offset_ms_ << " ms, "
                      << "rtt=" << rtt_ms_ << " ms" << std::endl;
            success = true;
            break;
        } else {
            std::cerr << "  ✗ Sync failed" << std::endl;
            if (attempt < max_attempts) {
                usleep(500000); // Wait 500ms before retry
            }
        }
    }

    if (!success) {
        std::cerr << "Warning: All " << max_attempts << " NTP sync attempts failed" << std::endl;
    }

    return success;
}

bool NTPSync::sync_once(const std::string& server_addr) {
    // Create UDP socket
    int sock = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
    if (sock < 0) {
        std::cerr << "Failed to create UDP socket: " << strerror(errno) << std::endl;
        return false;
    }

    // Set receive timeout (2 seconds)
    struct timeval timeout;
    timeout.tv_sec = 2;
    timeout.tv_usec = 0;
    if (setsockopt(sock, SOL_SOCKET, SO_RCVTIMEO, &timeout, sizeof(timeout)) < 0) {
        std::cerr << "Failed to set socket timeout: " << strerror(errno) << std::endl;
        close(sock);
        return false;
    }

    // Resolve server address
    struct sockaddr_in server_sockaddr;
    std::memset(&server_sockaddr, 0, sizeof(server_sockaddr));
    server_sockaddr.sin_family = AF_INET;
    server_sockaddr.sin_port = htons(123); // NTP port

    if (inet_pton(AF_INET, server_addr.c_str(), &server_sockaddr.sin_addr) <= 0) {
        std::cerr << "Invalid IP address: " << server_addr << std::endl;
        close(sock);
        return false;
    }

    // Prepare NTP request packet
    NTPPacket packet;
    std::memset(&packet, 0, sizeof(packet));
    packet.li_vn_mode = 0x1b; // LI=0, VN=3, Mode=3 (client)

    // Get transmit timestamp
    uint64_t t1_us = get_timestamp_us();
    uint32_t tx_sec, tx_frac;
    convert_to_ntp_time(t1_us, tx_sec, tx_frac);

    // Convert to network byte order
    packet.tx_timestamp_sec = htonl(tx_sec);
    packet.tx_timestamp_frac = htonl(tx_frac);

    // Send NTP request
    if (sendto(sock, &packet, sizeof(packet), 0,
               (struct sockaddr*)&server_sockaddr, sizeof(server_sockaddr)) < 0) {
        std::cerr << "Failed to send NTP request: " << strerror(errno) << std::endl;
        close(sock);
        return false;
    }

    // Receive NTP response
    NTPPacket response;
    socklen_t server_len = sizeof(server_sockaddr);
    ssize_t recv_len = recvfrom(sock, &response, sizeof(response), 0,
                                (struct sockaddr*)&server_sockaddr, &server_len);

    // Get receive timestamp
    uint64_t t4_us = get_timestamp_us();

    close(sock);

    if (recv_len < (ssize_t)sizeof(response)) {
        if (recv_len < 0) {
            std::cerr << "Failed to receive NTP response: " << strerror(errno) << std::endl;
        } else {
            std::cerr << "Received incomplete NTP response" << std::endl;
        }
        return false;
    }

    // Convert timestamps from network byte order
    uint32_t rx_sec = ntohl(response.rx_timestamp_sec);
    uint32_t rx_frac = ntohl(response.rx_timestamp_frac);
    uint32_t srv_tx_sec = ntohl(response.tx_timestamp_sec);
    uint32_t srv_tx_frac = ntohl(response.tx_timestamp_frac);

    // Extract timestamps
    // t1 = client send time (already have in t1_us)
    // t2 = server receive time
    // t3 = server transmit time
    // t4 = client receive time (already have in t4_us)

    uint64_t t2_us = convert_from_ntp_time(rx_sec, rx_frac);
    uint64_t t3_us = convert_from_ntp_time(srv_tx_sec, srv_tx_frac);

    // Calculate offset and round-trip time
    // offset = ((t2 - t1) + (t3 - t4)) / 2
    // rtt = (t4 - t1) - (t3 - t2)

    int64_t offset_us = (((int64_t)t2_us - (int64_t)t1_us) +
                        ((int64_t)t3_us - (int64_t)t4_us)) / 2;
    int64_t rtt_us = ((int64_t)t4_us - (int64_t)t1_us) -
                     ((int64_t)t3_us - (int64_t)t2_us);

    offset_ms_ = offset_us / 1000.0;
    rtt_ms_ = rtt_us / 1000.0;

    return true;
}

} // namespace survive_server
