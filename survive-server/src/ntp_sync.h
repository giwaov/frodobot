#pragma once

#include <string>
#include <cstdint>

namespace survive_server {

class NTPSync {
public:
    NTPSync();
    ~NTPSync();

    // Perform NTP sync with client
    // Returns true if at least one sync attempt succeeded
    // max_attempts: number of sync attempts (default 3)
    bool sync_with_client(const std::string& client_addr, int max_attempts = 3);

    // Get the time offset in milliseconds
    double get_offset_ms() const { return offset_ms_; }

    // Get the round-trip time in milliseconds
    double get_rtt_ms() const { return rtt_ms_; }

private:
    // Send single NTP request and calculate offset
    bool sync_once(const std::string& server_addr);

    double offset_ms_;
    double rtt_ms_;
};

} // namespace survive_server
