#include "camera_manager.h"
#include "rtsp_manager.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

namespace frodo {

// Global quit flag (set by signal handler in main)
extern volatile bool g_quit;

// Global pointer to CameraManager for stream threads
static CameraManager* g_camera_manager = nullptr;

CameraManager::CameraManager()
    : ctx_(nullptr), rtsp_mgr_(nullptr), running_(false), initialized_(false) {
    memset(&config_, 0, sizeof(config_));
    memset(vi_chn_, 0, sizeof(vi_chn_));
    memset(venc_chn_, 0, sizeof(venc_chn_));

    // Initialize H.265 codec data
    for (int i = 0; i < 4; i++) {
        h265_codec_data_[i].data = nullptr;
        h265_codec_data_[i].length = 0;
        h265_codec_data_[i].initialized = false;
    }
}

CameraManager::~CameraManager() {
    stop();

    // Free H.265 codec data
    for (int i = 0; i < 4; i++) {
        if (h265_codec_data_[i].data) {
            free(h265_codec_data_[i].data);
            h265_codec_data_[i].data = nullptr;
        }
    }

    if (ctx_) {
        free(ctx_);
        ctx_ = nullptr;
    }
}

bool CameraManager::initialize(const SystemConfig& config, RtspManager* rtsp_mgr) {
    if (initialized_) {
        fprintf(stderr, "CameraManager already initialized\n");
        return false;
    }

    if (!rtsp_mgr || !rtsp_mgr->isInitialized()) {
        fprintf(stderr, "RTSP manager must be initialized first\n");
        return false;
    }

    config_ = config;
    rtsp_mgr_ = rtsp_mgr;

    // Set global pointer for stream threads
    g_camera_manager = this;

    // Allocate MPI context
    ctx_ = (MpiContext*)malloc(sizeof(MpiContext));
    if (!ctx_) {
        fprintf(stderr, "Failed to allocate MPI context\n");
        return false;
    }
    memset(ctx_, 0, sizeof(MpiContext));

    // Initialize ISP
    if (!initISP()) {
        fprintf(stderr, "Failed to initialize ISP\n");
        free(ctx_);
        ctx_ = nullptr;
        return false;
    }

    // Initialize MPP system
    if (!initMPP()) {
        fprintf(stderr, "Failed to initialize MPP\n");
        deinitISP();
        free(ctx_);
        ctx_ = nullptr;
        return false;
    }

    // Create VI channels
    if (!createVIChannels()) {
        fprintf(stderr, "Failed to create VI channels\n");
        deinitMPP();
        deinitISP();
        free(ctx_);
        ctx_ = nullptr;
        return false;
    }

    // Set running flag BEFORE creating VENC channels
    // (VENC creation starts the stream threads)
    running_ = true;

    // Create VENC channels
    if (!createVENCChannels()) {
        fprintf(stderr, "Failed to create VENC channels\n");
        running_ = false;
        destroyVIChannels();
        deinitMPP();
        deinitISP();
        free(ctx_);
        ctx_ = nullptr;
        return false;
    }

    // Bind VI to VENC (zero-copy pipeline)
    if (!bindChannels()) {
        fprintf(stderr, "Failed to bind channels\n");
        destroyVENCChannels();
        destroyVIChannels();
        deinitMPP();
        deinitISP();
        free(ctx_);
        ctx_ = nullptr;
        return false;
    }

    initialized_ = true;
    printf("Camera manager initialized successfully\n");
    return true;
}

bool CameraManager::start() {
    if (!initialized_) {
        fprintf(stderr, "CameraManager not initialized\n");
        return false;
    }

    if (!running_) {
        fprintf(stderr, "CameraManager not running (streams already started during init)\n");
        return false;
    }

    printf("Camera manager started\n");
    return true;
}

void CameraManager::stop() {
    if (!running_) {
        return;
    }

    printf("Stopping camera manager...\n");
    running_ = false;

    // Wait for stream threads to finish
    for (int i = 0; i < 4; i++) {
        if (ctx_->venc[i].getStreamThread) {
            pthread_join(ctx_->venc[i].getStreamThread, nullptr);
        }
    }

    // Cleanup
    unbindChannels();
    destroyVENCChannels();
    destroyVIChannels();
    deinitMPP();
    deinitISP();

    initialized_ = false;
    printf("Camera manager stopped\n");
}

bool CameraManager::initISP() {
#ifdef RKAIQ
    RK_BOOL bMultictx = RK_TRUE;

    // Determine HDR mode for each camera
    rk_aiq_working_mode_t hdr_mode_0 = config_.cameras[0].hdr_mode
        ? RK_AIQ_WORKING_MODE_ISP_HDR2
        : RK_AIQ_WORKING_MODE_NORMAL;
    rk_aiq_working_mode_t hdr_mode_1 = config_.cameras[1].hdr_mode
        ? RK_AIQ_WORKING_MODE_ISP_HDR2
        : RK_AIQ_WORKING_MODE_NORMAL;

    printf("Initializing ISP:\n");
    printf("  Camera 0: %dx%d main, %dx%d sub, %d fps, HDR=%d\n",
           config_.cameras[0].main_width, config_.cameras[0].main_height,
           config_.cameras[0].sub_width, config_.cameras[0].sub_height,
           config_.cameras[0].fps, config_.cameras[0].hdr_mode);
    printf("  Camera 1: %dx%d main, %dx%d sub, %d fps, HDR=%d\n",
           config_.cameras[1].main_width, config_.cameras[1].main_height,
           config_.cameras[1].sub_width, config_.cameras[1].sub_height,
           config_.cameras[1].fps, config_.cameras[1].hdr_mode);
    printf("  IQ files: %s\n", config_.iq_file_dir);

    // Initialize ISP for camera 0 (front)
    if (SAMPLE_COMM_ISP_Init(0, hdr_mode_0, bMultictx, config_.iq_file_dir) != RK_SUCCESS) {
        fprintf(stderr, "Failed to init ISP for camera 0\n");
        return false;
    }
    if (SAMPLE_COMM_ISP_Run(0) != RK_SUCCESS) {
        fprintf(stderr, "Failed to run ISP for camera 0\n");
        return false;
    }
    if (SAMPLE_COMM_ISP_SetFrameRate(0, config_.cameras[0].fps) != RK_SUCCESS) {
        fprintf(stderr, "Failed to set framerate for camera 0\n");
        return false;
    }

    // Initialize ISP for camera 1 (rear)
    if (SAMPLE_COMM_ISP_Init(1, hdr_mode_1, bMultictx, config_.iq_file_dir) != RK_SUCCESS) {
        fprintf(stderr, "Failed to init ISP for camera 1\n");
        SAMPLE_COMM_ISP_Stop(0);
        return false;
    }
    if (SAMPLE_COMM_ISP_Run(1) != RK_SUCCESS) {
        fprintf(stderr, "Failed to run ISP for camera 1\n");
        SAMPLE_COMM_ISP_Stop(0);
        return false;
    }
    if (SAMPLE_COMM_ISP_SetFrameRate(1, config_.cameras[1].fps) != RK_SUCCESS) {
        fprintf(stderr, "Failed to set framerate for camera 1\n");
        SAMPLE_COMM_ISP_Stop(0);
        return false;
    }

    printf("ISP initialized successfully\n");
    return true;
#else
    fprintf(stderr, "RKAIQ not enabled\n");
    return false;
#endif
}

bool CameraManager::initMPP() {
    if (RK_MPI_SYS_Init() != RK_SUCCESS) {
        fprintf(stderr, "RK_MPI_SYS_Init failed\n");
        return false;
    }
    printf("MPP system initialized\n");
    return true;
}

bool CameraManager::createVIChannels() {
    printf("Creating VI channels...\n");

    for (int i = 0; i < 4; i++) {
        // Configure VI channel based on camera and stream type
        if (i == 0) {  // Camera 0 main stream
            ctx_->vi[i].u32Width = config_.cameras[0].main_width;
            ctx_->vi[i].u32Height = config_.cameras[0].main_height;
        } else if (i == 1) {  // Camera 0 sub stream
            ctx_->vi[i].u32Width = config_.cameras[0].sub_width;
            ctx_->vi[i].u32Height = config_.cameras[0].sub_height;
        } else if (i == 2) {  // Camera 1 main stream
            ctx_->vi[i].u32Width = config_.cameras[1].main_width;
            ctx_->vi[i].u32Height = config_.cameras[1].main_height;
        } else {  // Camera 1 sub stream
            ctx_->vi[i].u32Width = config_.cameras[1].sub_width;
            ctx_->vi[i].u32Height = config_.cameras[1].sub_height;
        }

        // Set device ID and pipe ID
        if (i < 2) {  // Camera 0
            ctx_->vi[i].s32DevId = 0;
            ctx_->vi[i].u32PipeId = 0;
            ctx_->vi[i].s32ChnId = i;
        } else {  // Camera 1
            ctx_->vi[i].s32DevId = 1;
            ctx_->vi[i].u32PipeId = 1;
            ctx_->vi[i].s32ChnId = i - 2;
        }

        // Configure VI attributes
        ctx_->vi[i].stChnAttr.stIspOpt.u32BufCount = 2;  // Double buffering
        ctx_->vi[i].stChnAttr.stIspOpt.enMemoryType = VI_V4L2_MEMORY_TYPE_DMABUF;
        ctx_->vi[i].stChnAttr.u32Depth = 0;
        ctx_->vi[i].stChnAttr.enPixelFormat = RK_FMT_YUV420SP;  // NV12
        ctx_->vi[i].stChnAttr.enCompressMode = COMPRESS_MODE_NONE;
        ctx_->vi[i].stChnAttr.stFrameRate.s32SrcFrameRate = -1;
        ctx_->vi[i].stChnAttr.stFrameRate.s32DstFrameRate = -1;

        // Create VI channel
        if (SAMPLE_COMM_VI_CreateChn(&ctx_->vi[i]) != RK_SUCCESS) {
            fprintf(stderr, "Failed to create VI channel %d\n", i);
            // Destroy previously created channels
            for (int j = 0; j < i; j++) {
                SAMPLE_COMM_VI_DestroyChn(&ctx_->vi[j]);
            }
            return false;
        }

        // Setup MPP_CHN_S structure
        vi_chn_[i].enModId = RK_ID_VI;
        vi_chn_[i].s32DevId = ctx_->vi[i].s32DevId;
        vi_chn_[i].s32ChnId = ctx_->vi[i].s32ChnId;

        printf("  VI[%d]: %dx%d, DevId=%d, ChnId=%d\n",
               i, ctx_->vi[i].u32Width, ctx_->vi[i].u32Height,
               ctx_->vi[i].s32DevId, ctx_->vi[i].s32ChnId);
    }

    printf("VI channels created successfully\n");
    return true;
}

bool CameraManager::createVENCChannels() {
    printf("Creating VENC channels...\n");

    CODEC_TYPE_E enCodecType = RK_CODEC_TYPE_H265;
    VENC_RC_MODE_E enRcMode = VENC_RC_MODE_H265CBR;  // Constant bitrate

    for (int i = 0; i < 4; i++) {
        ctx_->venc[i].s32ChnId = i;

        // Configure VENC channel based on camera and stream type
        if (i == 0) {  // Camera 0 main stream
            ctx_->venc[i].u32Width = config_.cameras[0].main_width;
            ctx_->venc[i].u32Height = config_.cameras[0].main_height;
            ctx_->venc[i].u32Fps = config_.cameras[0].fps;
            ctx_->venc[i].stChnAttr.stVencAttr.u32BufSize =
                config_.cameras[0].main_width * config_.cameras[0].main_height / 4;
        } else if (i == 1) {  // Camera 0 sub stream
            ctx_->venc[i].u32Width = config_.cameras[0].sub_width;
            ctx_->venc[i].u32Height = config_.cameras[0].sub_height;
            ctx_->venc[i].u32Fps = config_.cameras[0].fps;
            ctx_->venc[i].stChnAttr.stVencAttr.u32BufSize =
                config_.cameras[0].sub_width * config_.cameras[0].sub_height / 4;
        } else if (i == 2) {  // Camera 1 main stream
            ctx_->venc[i].u32Width = config_.cameras[1].main_width;
            ctx_->venc[i].u32Height = config_.cameras[1].main_height;
            ctx_->venc[i].u32Fps = config_.cameras[1].fps;
            ctx_->venc[i].stChnAttr.stVencAttr.u32BufSize =
                config_.cameras[1].main_width * config_.cameras[1].main_height / 4;
        } else {  // Camera 1 sub stream
            ctx_->venc[i].u32Width = config_.cameras[1].sub_width;
            ctx_->venc[i].u32Height = config_.cameras[1].sub_height;
            ctx_->venc[i].u32Fps = config_.cameras[1].fps;
            ctx_->venc[i].stChnAttr.stVencAttr.u32BufSize =
                config_.cameras[1].sub_width * config_.cameras[1].sub_height / 4;
        }

        // Common VENC settings
        // Use GOP from camera config (15 = 0.5s, 10 = 0.33s, 5 = 0.17s @ 30fps)
        int gop = (i < 2) ? config_.cameras[0].gop : config_.cameras[1].gop;
        ctx_->venc[i].u32Gop = gop;
        // Use bitrate from the camera config
        int bitrate = (i < 2) ? config_.cameras[0].bitrate : config_.cameras[1].bitrate;
        ctx_->venc[i].u32BitRate = bitrate;
        ctx_->venc[i].enCodecType = enCodecType;
        ctx_->venc[i].enRcMode = enRcMode;
        ctx_->venc[i].s32loopCount = -1;  // Infinite loop
        ctx_->venc[i].dstFilePath = nullptr;  // No file output
        ctx_->venc[i].stChnAttr.stVencAttr.u32Profile = 0;  // H.265 Main Profile
        ctx_->venc[i].stChnAttr.stGopAttr.enGopMode = VENC_GOPMODE_NORMALP;
        ctx_->venc[i].enable_buf_share = config_.enable_buf_share ? 1 : 0;

        // Set stream thread callback
        if (i == 0) {
            ctx_->venc[i].getStreamCbFunc = venc0StreamThread;
        } else if (i == 1) {
            ctx_->venc[i].getStreamCbFunc = venc1StreamThread;
        } else if (i == 2) {
            ctx_->venc[i].getStreamCbFunc = venc2StreamThread;
        } else {
            ctx_->venc[i].getStreamCbFunc = venc3StreamThread;
        }

        // Create VENC channel (this also starts the stream thread)
        if (SAMPLE_COMM_VENC_CreateChn(&ctx_->venc[i]) != RK_SUCCESS) {
            fprintf(stderr, "Failed to create VENC channel %d\n", i);
            // Destroy previously created channels
            for (int j = 0; j < i; j++) {
                SAMPLE_COMM_VENC_DestroyChn(&ctx_->venc[j]);
            }
            return false;
        }

        // Setup MPP_CHN_S structure
        venc_chn_[i].enModId = RK_ID_VENC;
        venc_chn_[i].s32DevId = 0;
        venc_chn_[i].s32ChnId = ctx_->venc[i].s32ChnId;

        printf("  VENC[%d]: %dx%d @ %d fps, bitrate=%d kbps, GOP=%d\n",
               i, ctx_->venc[i].u32Width, ctx_->venc[i].u32Height,
               ctx_->venc[i].u32Fps, ctx_->venc[i].u32BitRate, ctx_->venc[i].u32Gop);
    }

    printf("VENC channels created successfully\n");
    return true;
}

bool CameraManager::bindChannels() {
    printf("Binding VI to VENC (zero-copy pipeline)...\n");

    for (int i = 0; i < 4; i++) {
        if (SAMPLE_COMM_Bind(&vi_chn_[i], &venc_chn_[i]) != RK_SUCCESS) {
            fprintf(stderr, "Failed to bind VI[%d] to VENC[%d]\n", i, i);
            // Unbind previously bound channels
            for (int j = 0; j < i; j++) {
                SAMPLE_COMM_UnBind(&vi_chn_[j], &venc_chn_[j]);
            }
            return false;
        }
        printf("  VI[%d] -> VENC[%d]\n", i, i);
    }

    printf("Channels bound successfully\n");
    return true;
}

void CameraManager::unbindChannels() {
    for (int i = 0; i < 4; i++) {
        SAMPLE_COMM_UnBind(&vi_chn_[i], &venc_chn_[i]);
    }
}

void CameraManager::destroyVENCChannels() {
    for (int i = 0; i < 4; i++) {
        SAMPLE_COMM_VENC_DestroyChn(&ctx_->venc[i]);
    }
}

void CameraManager::destroyVIChannels() {
    for (int i = 0; i < 4; i++) {
        SAMPLE_COMM_VI_DestroyChn(&ctx_->vi[i]);
    }
}

void CameraManager::deinitISP() {
#ifdef RKAIQ
    SAMPLE_COMM_ISP_Stop(0);
    SAMPLE_COMM_ISP_Stop(1);
    printf("ISP deinitialized\n");
#endif
}

void CameraManager::deinitMPP() {
    RK_MPI_SYS_Exit();
    printf("MPP system deinitialized\n");
}

// Stream thread functions
void* CameraManager::venc0StreamThread(void* arg) {
    SAMPLE_VENC_CTX_S* ctx = (SAMPLE_VENC_CTX_S*)arg;
    if (g_camera_manager) {
        g_camera_manager->processStream(0, ctx);
    }
    return nullptr;
}

void* CameraManager::venc1StreamThread(void* arg) {
    SAMPLE_VENC_CTX_S* ctx = (SAMPLE_VENC_CTX_S*)arg;
    if (g_camera_manager) {
        g_camera_manager->processStream(1, ctx);
    }
    return nullptr;
}

void* CameraManager::venc2StreamThread(void* arg) {
    SAMPLE_VENC_CTX_S* ctx = (SAMPLE_VENC_CTX_S*)arg;
    if (g_camera_manager) {
        g_camera_manager->processStream(2, ctx);
    }
    return nullptr;
}

void* CameraManager::venc3StreamThread(void* arg) {
    SAMPLE_VENC_CTX_S* ctx = (SAMPLE_VENC_CTX_S*)arg;
    if (g_camera_manager) {
        g_camera_manager->processStream(3, ctx);
    }
    return nullptr;
}

void CameraManager::processStream(int channel_id, SAMPLE_VENC_CTX_S* venc_ctx) {
    printf("Stream thread %d started\n", channel_id);
    void* pData = nullptr;
    const uint32_t MAX_CODEC_SIZE = 4096;  // Maximum size for codec data (VPS+SPS+PPS)

    while (!g_quit && running_) {
        // Get encoded frame from hardware encoder
        RK_S32 ret = SAMPLE_COMM_VENC_GetStream(venc_ctx, &pData);
        if (ret == RK_SUCCESS) {
            // Check if this frame contains parameter set NAL units (VPS/SPS/PPS)
            // These are typically in the first I-frame
            if (!h265_codec_data_[channel_id].initialized) {
                // Check each NAL unit in this frame
                bool has_vps = false, has_sps = false, has_pps = false;

                for (RK_U32 i = 0; i < venc_ctx->stFrame.pstPack->u32DataNum; i++) {
                    H265E_NALU_TYPE_E nalu_type = venc_ctx->stFrame.pstPack->stPackInfo[i].u32PackType.enH265EType;

                    if (nalu_type == H265E_NALU_VPS) has_vps = true;
                    if (nalu_type == H265E_NALU_SPS) has_sps = true;
                    if (nalu_type == H265E_NALU_PPS) has_pps = true;
                }

                // If this frame has all three parameter sets, capture the entire frame
                if (has_vps && has_sps && has_pps) {
                    uint32_t frame_len = venc_ctx->stFrame.pstPack->u32Len;

                    if (frame_len < MAX_CODEC_SIZE) {
                        h265_codec_data_[channel_id].data = (uint8_t*)malloc(frame_len);
                        if (h265_codec_data_[channel_id].data) {
                            memcpy(h265_codec_data_[channel_id].data, pData, frame_len);
                            h265_codec_data_[channel_id].length = frame_len;
                            h265_codec_data_[channel_id].initialized = true;

                            printf("[Stream %d] Captured H.265 codec data (%u bytes, %u NAL units)\n",
                                   channel_id, frame_len, venc_ctx->stFrame.pstPack->u32DataNum);

                            // Update RTSP session with codec parameters
                            rtsp_mgr_->lock();
                            rtsp_session_handle session = rtsp_mgr_->getSession(channel_id);
                            if (session) {
                                rtsp_set_video(session, RTSP_CODEC_ID_VIDEO_H265,
                                             h265_codec_data_[channel_id].data,
                                             h265_codec_data_[channel_id].length);
                                printf("[Stream %d] Updated RTSP session with H.265 codec parameters\n",
                                       channel_id);
                            }
                            rtsp_mgr_->unlock();
                        }
                    }
                }
            }

            // Transmit frame via RTSP
            rtsp_mgr_->lock();
            rtsp_mgr_->transmitVideo(channel_id, (const uint8_t*)pData,
                                     venc_ctx->stFrame.pstPack->u32Len,
                                     venc_ctx->stFrame.pstPack->u64PTS);
            rtsp_mgr_->processEvents();
            rtsp_mgr_->unlock();

            // Release frame back to encoder
            SAMPLE_COMM_VENC_ReleaseStream(venc_ctx);
        }
        usleep(1000);  // 1ms sleep
    }

    printf("Stream thread %d stopped\n", channel_id);
}

// Change bitrate dynamically for a specific camera
bool CameraManager::setBitrate(int camera_id, int bitrate_kbps) {
    if (!running_) {
        fprintf(stderr, "Cannot change bitrate: camera not running\n");
        return false;
    }

    if (camera_id < 0 || camera_id > 1) {
        fprintf(stderr, "Invalid camera_id: %d (must be 0 or 1)\n", camera_id);
        return false;
    }

    if (bitrate_kbps < 100 || bitrate_kbps > 20000) {
        fprintf(stderr, "Invalid bitrate: %d kbps (must be 100-20000)\n", bitrate_kbps);
        return false;
    }

    // Each camera has 2 channels: main (HD) and sub (SD)
    // Camera 0: channels 0 and 1
    // Camera 1: channels 2 and 3
    int main_channel = camera_id * 2;
    int sub_channel = camera_id * 2 + 1;

    printf("Changing bitrate for camera %d to %d kbps...\n", camera_id, bitrate_kbps);

    // Calculate sub-stream bitrate (proportional to resolution)
    // Sub stream is typically 720x576, main is 1920x1080
    // Ratio: (720*576) / (1920*1080) ≈ 0.2
    int sub_bitrate_kbps = bitrate_kbps / 5;  // 20% of main bitrate

    // Change main stream bitrate using ChnAttr
    VENC_CHN_ATTR_S chnAttr;
    memset(&chnAttr, 0, sizeof(chnAttr));

    RK_S32 ret = RK_MPI_VENC_GetChnAttr(main_channel, &chnAttr);
    if (ret != RK_SUCCESS) {
        fprintf(stderr, "RK_MPI_VENC_GetChnAttr failed for channel %d: %d\n", main_channel, ret);
        return false;
    }

    // Update bitrate in RC attributes (for H.265 CBR mode)
    chnAttr.stRcAttr.stH265Cbr.u32BitRate = bitrate_kbps;

    ret = RK_MPI_VENC_SetChnAttr(main_channel, &chnAttr);
    if (ret != RK_SUCCESS) {
        fprintf(stderr, "RK_MPI_VENC_SetChnAttr failed for channel %d: %d\n", main_channel, ret);
        return false;
    }

    printf("  Main stream (channel %d): %d kbps\n", main_channel, bitrate_kbps);

    // Change sub stream bitrate
    memset(&chnAttr, 0, sizeof(chnAttr));
    ret = RK_MPI_VENC_GetChnAttr(sub_channel, &chnAttr);
    if (ret != RK_SUCCESS) {
        fprintf(stderr, "RK_MPI_VENC_GetChnAttr failed for channel %d: %d\n", sub_channel, ret);
        // Don't fail entirely - main stream bitrate was changed successfully
        return true;
    }

    chnAttr.stRcAttr.stH265Cbr.u32BitRate = sub_bitrate_kbps;

    ret = RK_MPI_VENC_SetChnAttr(sub_channel, &chnAttr);
    if (ret != RK_SUCCESS) {
        fprintf(stderr, "RK_MPI_VENC_SetChnAttr failed for channel %d: %d\n", sub_channel, ret);
        // Don't fail entirely - main stream bitrate was changed successfully
        return true;
    }

    printf("  Sub stream (channel %d): %d kbps\n", sub_channel, sub_bitrate_kbps);

    // Update stored configuration
    config_.cameras[camera_id].bitrate = bitrate_kbps;

    printf("Bitrate changed successfully for camera %d\n", camera_id);
    return true;
}

// Get current bitrate for a stream channel
int CameraManager::getBitrateForChannel(int channel_id) const {
    if (channel_id < 0 || channel_id > 3) {
        return 0;
    }

    if (!running_) {
        return 0;
    }

    // Query actual bitrate from encoder
    VENC_CHN_ATTR_S chnAttr;
    memset(&chnAttr, 0, sizeof(chnAttr));

    RK_S32 ret = RK_MPI_VENC_GetChnAttr(channel_id, &chnAttr);
    if (ret != RK_SUCCESS) {
        fprintf(stderr, "RK_MPI_VENC_GetChnAttr failed for channel %d: %d\n", channel_id, ret);
        return 0;
    }

    // Return actual bitrate from H.265 CBR settings
    return chnAttr.stRcAttr.stH265Cbr.u32BitRate;
}

} // namespace frodo
