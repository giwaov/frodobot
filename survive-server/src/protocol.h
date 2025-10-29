#pragma once

#include <msgpack.hpp>
#include <string>
#include <vector>
#include <cstdint>

namespace survive_server {

// Lighthouse configuration message
struct LighthouseInfo {
    int id;
    std::array<double, 3> position;
    std::array<double, 4> orientation; // quaternion [w, x, y, z]

    MSGPACK_DEFINE_MAP(id, position, orientation);
};

struct ConfigMessage {
    std::string type = "config";
    uint64_t timestamp;
    std::vector<LighthouseInfo> lighthouses;

    MSGPACK_DEFINE_MAP(type, timestamp, lighthouses);
};

// Pose update message
struct ObjectPose {
    std::string name;
    std::string serial;
    std::array<double, 3> position;
    std::array<double, 4> rotation; // quaternion [w, x, y, z]
    std::array<double, 3> velocity;
    std::array<double, 3> angular_velocity;

    MSGPACK_DEFINE_MAP(name, serial, position, rotation, velocity, angular_velocity);
};

struct PoseMessage {
    std::string type = "pose";
    uint64_t timestamp;
    uint32_t tracker_time;
    std::vector<ObjectPose> objects;

    MSGPACK_DEFINE_MAP(type, timestamp, tracker_time, objects);
};

// NTP packet structure (simplified)
struct NTPPacket {
    uint8_t li_vn_mode;      // Leap indicator, version, mode
    uint8_t stratum;
    uint8_t poll;
    uint8_t precision;
    uint32_t root_delay;
    uint32_t root_dispersion;
    uint32_t ref_id;
    uint32_t ref_timestamp_sec;
    uint32_t ref_timestamp_frac;
    uint32_t orig_timestamp_sec;
    uint32_t orig_timestamp_frac;
    uint32_t rx_timestamp_sec;
    uint32_t rx_timestamp_frac;
    uint32_t tx_timestamp_sec;
    uint32_t tx_timestamp_frac;
} __attribute__((packed));

} // namespace survive_server
