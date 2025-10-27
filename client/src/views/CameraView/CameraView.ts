import { View } from '../View';
import { SensorData } from '../../types';
import { WebSocketConnection } from '../../websocket';
import { AdaptiveBitrateController } from '../../AdaptiveBitrateController';

/**
 * Camera view for RTSP stream selection and display
 * Allows selection of camera (front/rear) and quality (HD/SD)
 * Supports adaptive bitrate control via WebRTC
 */
export class CameraView implements View {
  private container: HTMLElement;
  private wsConnection: WebSocketConnection | null = null;
  private adaptiveController: AdaptiveBitrateController | null = null;
  private peerConnection: RTCPeerConnection | null = null;
  private webrtcWebSocket: WebSocket | null = null;

  private isActive = false;
  private selectedCamera: 'front' | 'rear' = 'front';
  private selectedQuality: 'hd' | 'sd' = 'sd';
  private rtspUrls: { [key: string]: string} = {
    'front-hd': 'rtsp://localhost:554/live/0',
    'front-sd': 'rtsp://localhost:554/live/1',
    'rear-hd': 'rtsp://localhost:554/live/2',
    'rear-sd': 'rtsp://localhost:554/live/3',
  };
  private webrtcStreams: { [key: string]: string } = {
    'front-hd': 'front-hd',
    'front-sd': 'front-sd',
    'rear-hd': 'rear-hd',
    'rear-sd': 'rear-sd',
  };

  constructor(container: HTMLElement) {
    this.container = container;
    this.container.style.display = 'none';

    // Create camera view UI
    this.container.innerHTML = `
      <div style="display: flex; flex-direction: column; height: 100%; background: #0a0e27;">
        <!-- Camera Controls -->
        <div class="camera-controls" style="padding: 20px; background: #151b35; border-bottom: 2px solid #667eea;">
          <!-- Camera Selection -->
          <div style="margin-bottom: 15px;">
            <label style="display: block; color: #a0a0a0; font-size: 14px; margin-bottom: 8px; font-weight: 500;">
              Camera
            </label>
            <div style="display: flex; gap: 10px;">
              <button class="camera-select-btn active" id="camera-front-btn"
                style="flex: 1; padding: 10px 20px; background: #667eea; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: 500; transition: all 0.2s;">
                📹 Front
              </button>
              <button class="camera-select-btn" id="camera-rear-btn"
                style="flex: 1; padding: 10px 20px; background: #1e293b; color: #a0a0a0; border: 1px solid #334155; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: 500; transition: all 0.2s;">
                📹 Rear
              </button>
            </div>
          </div>

          <!-- Quality Selection -->
          <div style="margin-bottom: 15px;">
            <label style="display: block; color: #a0a0a0; font-size: 14px; margin-bottom: 8px; font-weight: 500;">
              Quality
            </label>
            <div style="display: flex; gap: 10px;">
              <button class="camera-select-btn active" id="quality-sd-btn"
                style="flex: 1; padding: 10px 20px; background: #667eea; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: 500; transition: all 0.2s;">
                SD (720×576)
              </button>
              <button class="camera-select-btn" id="quality-hd-btn"
                style="flex: 1; padding: 10px 20px; background: #1e293b; color: #a0a0a0; border: 1px solid #334155; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: 500; transition: all 0.2s;">
                HD (1920×1080)
              </button>
            </div>
          </div>

          <!-- Stream URL Display -->
          <div style="margin-bottom: 15px;">
            <label style="display: block; color: #a0a0a0; font-size: 14px; margin-bottom: 8px; font-weight: 500;">
              Stream URL
            </label>
            <div style="display: flex; gap: 8px; align-items: center;">
              <code id="stream-url-display"
                style="flex: 1; padding: 10px; background: #0a0e27; color: #60a5fa; border: 1px solid #334155; border-radius: 4px; font-size: 12px; font-family: 'Courier New', monospace; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">
                rtsp://localhost:554/live/1
              </code>
              <button id="copy-stream-url-btn"
                style="padding: 10px 16px; background: #059669; color: white; border: none; border-radius: 4px; cursor: pointer; font-size: 12px; white-space: nowrap; transition: background 0.2s;">
                📋 Copy
              </button>
              <button id="open-vlc-btn"
                style="padding: 10px 16px; background: #dc2626; color: white; border: none; border-radius: 4px; cursor: pointer; font-size: 12px; white-space: nowrap;">
                ▶️ VLC
              </button>
            </div>
          </div>

          <!-- Stream Info -->
          <div id="stream-info" style="margin-top: 10px; padding: 10px; background: rgba(102, 126, 234, 0.1); border-left: 3px solid #667eea; border-radius: 4px; color: #e0e0e0; font-size: 13px;">
            <strong>Front Camera</strong> - 720×576 @ 30 FPS (H.265, ~1.5 Mbps)
          </div>

          <!-- Adaptive Bitrate Toggle -->
          <div style="margin-top: 15px;">
            <label style="display: flex; align-items: center; gap: 10px; color: #a0a0a0; font-size: 14px; margin-bottom: 10px; cursor: pointer;">
              <input type="checkbox" id="adaptive-bitrate-toggle" style="width: 18px; height: 18px; cursor: pointer;">
              <span style="font-weight: 500;">Adaptive Bitrate (Auto)</span>
            </label>
            <div id="adaptive-status" style="padding: 8px 12px; background: rgba(59, 130, 246, 0.1); border-left: 3px solid #3b82f6; border-radius: 4px; color: #60a5fa; font-size: 11px; display: none; margin-bottom: 10px;">
              Monitoring network conditions...
            </div>
          </div>

          <!-- Manual Bitrate Control -->
          <div id="manual-bitrate-controls">
            <label style="display: block; color: #a0a0a0; font-size: 14px; margin-bottom: 8px; font-weight: 500;">
              Manual Bitrate Control
            </label>
            <div style="display: flex; gap: 10px; margin-bottom: 10px;">
              <button class="bitrate-preset-btn" data-bitrate="256"
                style="flex: 1; padding: 8px 12px; background: #1e293b; color: #a0a0a0; border: 1px solid #334155; border-radius: 4px; cursor: pointer; font-size: 12px; font-weight: 500; transition: all 0.2s;">
                LTE Low<br><span style="font-size: 10px; opacity: 0.7;">256 kbps</span>
              </button>
              <button class="bitrate-preset-btn" data-bitrate="512"
                style="flex: 1; padding: 8px 12px; background: #1e293b; color: #a0a0a0; border: 1px solid #334155; border-radius: 4px; cursor: pointer; font-size: 12px; font-weight: 500; transition: all 0.2s;">
                LTE<br><span style="font-size: 10px; opacity: 0.7;">512 kbps</span>
              </button>
              <button class="bitrate-preset-btn" data-bitrate="1024"
                style="flex: 1; padding: 8px 12px; background: #1e293b; color: #a0a0a0; border: 1px solid #334155; border-radius: 4px; cursor: pointer; font-size: 12px; font-weight: 500; transition: all 0.2s;">
                WiFi Low<br><span style="font-size: 10px; opacity: 0.7;">1024 kbps</span>
              </button>
              <button class="bitrate-preset-btn" data-bitrate="4096"
                style="flex: 1; padding: 8px 12px; background: #1e293b; color: #a0a0a0; border: 1px solid #334155; border-radius: 4px; cursor: pointer; font-size: 12px; font-weight: 500; transition: all 0.2s;">
                WiFi HD<br><span style="font-size: 10px; opacity: 0.7;">4096 kbps</span>
              </button>
            </div>
            <div style="display: flex; gap: 10px; align-items: center;">
              <input type="range" id="bitrate-slider" min="100" max="8000" value="1024" step="100"
                style="flex: 1; height: 6px; background: #334155; border-radius: 3px; outline: none; cursor: pointer;">
              <span id="bitrate-value" style="min-width: 80px; color: #60a5fa; font-size: 13px; font-weight: 600;">1024 kbps</span>
              <button id="set-bitrate-btn"
                style="padding: 8px 16px; background: #059669; color: white; border: none; border-radius: 4px; cursor: pointer; font-size: 12px; font-weight: 500; white-space: nowrap; transition: background 0.2s;">
                Apply
              </button>
            </div>
            <div id="bitrate-status" style="margin-top: 8px; padding: 6px 10px; background: rgba(6, 95, 70, 0.2); border-left: 3px solid #059669; border-radius: 4px; color: #4ade80; font-size: 11px; display: none;">
              Current: <span id="current-bitrate">-</span> kbps
            </div>
          </div>
        </div>

        <!-- MSE Video Player (lower latency than WebRTC) -->
        <div style="flex: 1; overflow: hidden; display: flex; align-items: center; justify-content: center; background: #000;">
          <video
            id="mse-player"
            style="width: 100%; height: 100%; object-fit: contain;"
            autoplay
            muted
            playsinline
            controls>
          </video>
        </div>
      </div>
    `;

    // Setup event listeners
    this.setupEventListeners();
  }

  private setupEventListeners(): void {
    // Camera selection
    const frontBtn = this.container.querySelector('#camera-front-btn') as HTMLButtonElement;
    const rearBtn = this.container.querySelector('#camera-rear-btn') as HTMLButtonElement;

    frontBtn?.addEventListener('click', () => {
      this.selectedCamera = 'front';
      this.updateButtonStates();
      this.updateStreamDisplay();
    });

    rearBtn?.addEventListener('click', () => {
      this.selectedCamera = 'rear';
      this.updateButtonStates();
      this.updateStreamDisplay();
    });

    // Quality selection
    const hdBtn = this.container.querySelector('#quality-hd-btn') as HTMLButtonElement;
    const sdBtn = this.container.querySelector('#quality-sd-btn') as HTMLButtonElement;

    hdBtn?.addEventListener('click', () => {
      this.selectedQuality = 'hd';
      this.updateButtonStates();
      this.updateStreamDisplay();
    });

    sdBtn?.addEventListener('click', () => {
      this.selectedQuality = 'sd';
      this.updateButtonStates();
      this.updateStreamDisplay();
    });

    // Copy URL button
    const copyBtn = this.container.querySelector('#copy-stream-url-btn') as HTMLButtonElement;
    copyBtn?.addEventListener('click', () => {
      this.copyStreamUrl();
    });

    // Open in VLC button
    const vlcBtn = this.container.querySelector('#open-vlc-btn') as HTMLButtonElement;
    vlcBtn?.addEventListener('click', () => {
      this.openInVLC();
    });

    // Bitrate slider
    const bitrateSlider = this.container.querySelector('#bitrate-slider') as HTMLInputElement;
    const bitrateValue = this.container.querySelector('#bitrate-value') as HTMLElement;
    bitrateSlider?.addEventListener('input', () => {
      if (bitrateValue) {
        bitrateValue.textContent = `${bitrateSlider.value} kbps`;
      }
    });

    // Bitrate preset buttons
    const presetBtns = this.container.querySelectorAll('.bitrate-preset-btn');
    presetBtns.forEach(btn => {
      btn.addEventListener('click', () => {
        const bitrate = (btn as HTMLElement).getAttribute('data-bitrate');
        if (bitrate && bitrateSlider && bitrateValue) {
          bitrateSlider.value = bitrate;
          bitrateValue.textContent = `${bitrate} kbps`;
        }
      });
    });

    // Apply bitrate button
    const setBitrateBtn = this.container.querySelector('#set-bitrate-btn') as HTMLButtonElement;
    setBitrateBtn?.addEventListener('click', () => {
      this.setBitrate();
    });

    // Adaptive bitrate toggle
    const adaptiveToggle = this.container.querySelector('#adaptive-bitrate-toggle') as HTMLInputElement;
    adaptiveToggle?.addEventListener('change', () => {
      this.toggleAdaptiveMode(adaptiveToggle.checked);
    });
  }

  public setWebSocketConnection(ws: WebSocketConnection): void {
    this.wsConnection = ws;

    // Initialize adaptive controller
    const cameraId = this.selectedCamera === 'front' ? 0 : 1;
    this.adaptiveController = new AdaptiveBitrateController(ws, cameraId);

    // Setup callbacks
    this.adaptiveController.onBitrateChanged((bitrate) => {
      this.updateBitrateDisplay(bitrate);
    });

    this.adaptiveController.onStatusUpdated((status) => {
      this.updateAdaptiveStatus(status);
    });
  }

  private setBitrate(): void {
    if (!this.wsConnection) {
      console.error('WebSocket connection not available');
      alert('WebSocket connection not available. Please refresh the page.');
      return;
    }

    const bitrateSlider = this.container.querySelector('#bitrate-slider') as HTMLInputElement;
    const setBitrateBtn = this.container.querySelector('#set-bitrate-btn') as HTMLButtonElement;
    const bitrateStatus = this.container.querySelector('#bitrate-status') as HTMLElement;
    const currentBitrate = this.container.querySelector('#current-bitrate') as HTMLElement;

    if (!bitrateSlider) {
      return;
    }

    const bitrateKbps = parseInt(bitrateSlider.value);
    const cameraId = this.selectedCamera === 'front' ? 0 : 1;

    // Disable button during request
    if (setBitrateBtn) {
      setBitrateBtn.disabled = true;
      setBitrateBtn.textContent = 'Applying...';
    }

    // Send command to server
    this.wsConnection.sendCommand('set_bitrate', {
      camera_id: cameraId,
      bitrate_kbps: bitrateKbps
    }, (response: any) => {
      // Re-enable button
      if (setBitrateBtn) {
        setBitrateBtn.disabled = false;
        setBitrateBtn.textContent = 'Apply';
      }

      if (response.success) {
        console.log('Bitrate changed successfully:', response.message);

        // Show success status
        if (bitrateStatus && currentBitrate) {
          currentBitrate.textContent = bitrateKbps.toString();
          bitrateStatus.style.display = 'block';
          bitrateStatus.style.background = 'rgba(6, 95, 70, 0.2)';
          bitrateStatus.style.borderColor = '#059669';
          bitrateStatus.style.color = '#4ade80';
        }

        // Show visual feedback on button
        const originalBg = setBitrateBtn?.style.background;
        if (setBitrateBtn) {
          setBitrateBtn.style.background = '#4ade80';
          setTimeout(() => {
            setBitrateBtn.style.background = originalBg || '#059669';
          }, 1000);
        }
      } else {
        console.error('Failed to change bitrate:', response.error);
        alert(`Failed to change bitrate: ${response.error}`);

        // Show error status
        if (bitrateStatus) {
          bitrateStatus.style.display = 'block';
          bitrateStatus.style.background = 'rgba(127, 29, 29, 0.2)';
          bitrateStatus.style.borderColor = '#dc2626';
          bitrateStatus.style.color = '#f87171';
          bitrateStatus.innerHTML = `Error: ${response.error}`;
        }
      }
    });
  }

  private updateButtonStates(): void {
    // Update camera buttons
    const frontBtn = this.container.querySelector('#camera-front-btn') as HTMLButtonElement;
    const rearBtn = this.container.querySelector('#camera-rear-btn') as HTMLButtonElement;

    if (frontBtn && rearBtn) {
      if (this.selectedCamera === 'front') {
        frontBtn.style.background = '#667eea';
        frontBtn.style.color = 'white';
        frontBtn.style.border = 'none';
        rearBtn.style.background = '#1e293b';
        rearBtn.style.color = '#a0a0a0';
        rearBtn.style.border = '1px solid #334155';
      } else {
        rearBtn.style.background = '#667eea';
        rearBtn.style.color = 'white';
        rearBtn.style.border = 'none';
        frontBtn.style.background = '#1e293b';
        frontBtn.style.color = '#a0a0a0';
        frontBtn.style.border = '1px solid #334155';
      }
    }

    // Update quality buttons
    const hdBtn = this.container.querySelector('#quality-hd-btn') as HTMLButtonElement;
    const sdBtn = this.container.querySelector('#quality-sd-btn') as HTMLButtonElement;

    if (hdBtn && sdBtn) {
      if (this.selectedQuality === 'hd') {
        hdBtn.style.background = '#667eea';
        hdBtn.style.color = 'white';
        hdBtn.style.border = 'none';
        sdBtn.style.background = '#1e293b';
        sdBtn.style.color = '#a0a0a0';
        sdBtn.style.border = '1px solid #334155';
      } else {
        sdBtn.style.background = '#667eea';
        sdBtn.style.color = 'white';
        sdBtn.style.border = 'none';
        hdBtn.style.background = '#1e293b';
        hdBtn.style.color = '#a0a0a0';
        hdBtn.style.border = '1px solid #334155';
      }
    }
  }

  private updateStreamDisplay(): void {
    const streamKey = `${this.selectedCamera}-${this.selectedQuality}`;
    const rtspUrl = this.rtspUrls[streamKey];
    const webrtcStream = this.webrtcStreams[streamKey];

    // Update RTSP URL display
    const urlDisplay = this.container.querySelector('#stream-url-display') as HTMLElement;
    if (urlDisplay) {
      // Replace localhost with actual device IP for external access
      const displayUrl = rtspUrl.replace('localhost', window.location.hostname);
      urlDisplay.textContent = displayUrl;
    }

    // Update stream info
    const infoDisplay = this.container.querySelector('#stream-info') as HTMLElement;
    if (infoDisplay) {
      const cameraName = this.selectedCamera === 'front' ? 'Front' : 'Rear';
      const resolution = this.selectedQuality === 'hd' ? '1920×1080' : '720×576';
      const bitrate = this.selectedQuality === 'hd' ? '~4 Mbps' : '~1.5 Mbps';

      infoDisplay.innerHTML = `
        <strong>${cameraName} Camera</strong> - ${resolution} @ 30 FPS (H.265, ${bitrate})
      `;
    }

    // Update MSE player (using go2rtc's MSE endpoint for lower latency)
    const video = this.container.querySelector('#mse-player') as HTMLVideoElement;
    if (video) {
      // Use go2rtc's MSE endpoint - provides lower latency than WebRTC for local streams
      const mseUrl = `http://${window.location.hostname}:1984/api/stream.mp4?src=${webrtcStream}`;
      video.src = mseUrl;
      video.load();
      video.play().catch(err => {
        console.warn('Autoplay prevented, user interaction may be required:', err);
      });
    }
  }

  private getCurrentStreamUrl(): string {
    const streamKey = `${this.selectedCamera}-${this.selectedQuality}`;
    const url = this.rtspUrls[streamKey];
    return url.replace('localhost', window.location.hostname);
  }

  private copyStreamUrl(): void {
    const url = this.getCurrentStreamUrl();

    navigator.clipboard.writeText(url).then(() => {
      // Show success feedback
      const copyBtn = this.container.querySelector('#copy-stream-url-btn') as HTMLButtonElement;
      if (copyBtn) {
        const originalHTML = copyBtn.innerHTML;
        copyBtn.innerHTML = '✓ Copied!';
        copyBtn.style.background = '#4ade80';

        setTimeout(() => {
          copyBtn.innerHTML = originalHTML;
          copyBtn.style.background = '#059669';
        }, 2000);
      }
    }).catch(err => {
      console.error('Failed to copy URL:', err);
      alert('Failed to copy URL to clipboard');
    });
  }

  private openInVLC(): void {
    const url = this.getCurrentStreamUrl();

    // Try to open VLC protocol handler
    const vlcUrl = `vlc://${url.replace('rtsp://', '')}`;
    window.open(vlcUrl, '_blank');

    // Also show instructions
    setTimeout(() => {
      const shouldShowInstructions = confirm(
        'If VLC did not open automatically:\n\n' +
        '1. Open VLC Media Player\n' +
        '2. Go to Media > Open Network Stream\n' +
        '3. Paste this URL:\n' +
        url + '\n\n' +
        'Click OK to copy the URL to clipboard.'
      );

      if (shouldShowInstructions) {
        this.copyStreamUrl();
      }
    }, 500);
  }

  // View interface implementation
  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';
    this.updateStreamDisplay();
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';
  }

  private toggleAdaptiveMode(enabled: boolean): void {
    const manualControls = this.container.querySelector('#manual-bitrate-controls') as HTMLElement;
    const adaptiveStatus = this.container.querySelector('#adaptive-status') as HTMLElement;

    if (enabled) {
      // Enable adaptive mode
      if (manualControls) {
        manualControls.style.opacity = '0.5';
        manualControls.style.pointerEvents = 'none';
      }

      if (adaptiveStatus) {
        adaptiveStatus.style.display = 'block';
      }

      // Setup WebRTC connection for stats monitoring
      this.setupWebRTC();

      if (this.adaptiveController) {
        this.adaptiveController.enable();
      }
    } else {
      // Disable adaptive mode
      if (manualControls) {
        manualControls.style.opacity = '1';
        manualControls.style.pointerEvents = 'auto';
      }

      if (adaptiveStatus) {
        adaptiveStatus.style.display = 'none';
      }

      if (this.adaptiveController) {
        this.adaptiveController.disable();
      }

      this.teardownWebRTC();
    }
  }

  private async setupWebRTC(): Promise<void> {
    const streamKey = `${this.selectedCamera}-${this.selectedQuality}`;
    const webrtcStream = this.webrtcStreams[streamKey];

    try {
      // Create WebSocket connection to go2rtc first
      const wsUrl = `ws://${window.location.hostname}:1984/api/ws?src=${webrtcStream}`;
      this.webrtcWebSocket = new WebSocket(wsUrl);

      // Wait for WebSocket to open before setting up WebRTC
      this.webrtcWebSocket.onopen = async () => {
        console.log('WebSocket connected to go2rtc');

        // Now create peer connection after WebSocket is ready
        this.peerConnection = new RTCPeerConnection({
          iceServers: [{ urls: 'stun:stun.l.google.com:19302' }],
          bundlePolicy: 'max-bundle',
        });

        // Handle incoming track
        this.peerConnection.ontrack = (event) => {
          console.log('Received track from WebRTC:', event.track.kind);
          const video = this.container.querySelector('#mse-player') as HTMLVideoElement;
          if (video && event.streams[0]) {
            video.srcObject = event.streams[0];
            video.play().catch((err) => console.warn('Autoplay prevented:', err));
          }
        };

        // Handle ICE candidates
        this.peerConnection.onicecandidate = (event) => {
          const candidate = event.candidate ? event.candidate.candidate : '';
          if (this.webrtcWebSocket && this.webrtcWebSocket.readyState === WebSocket.OPEN) {
            this.webrtcWebSocket.send(JSON.stringify({
              type: 'webrtc/candidate',
              value: candidate,
            }));
          }
        };

        // Monitor connection state
        this.peerConnection.onconnectionstatechange = () => {
          console.log('WebRTC connection state:', this.peerConnection?.connectionState);
          if (this.peerConnection?.connectionState === 'connected') {
            this.updateAdaptiveStatus('WebRTC connected, monitoring...');
            // Attach adaptive controller after connection is established
            if (this.adaptiveController && this.peerConnection) {
              this.adaptiveController.attach(this.peerConnection);
              console.log('Adaptive bitrate controller attached');
            }
          } else if (this.peerConnection?.connectionState === 'failed' ||
                     this.peerConnection?.connectionState === 'disconnected') {
            this.updateAdaptiveStatus('WebRTC connection lost');
          }
        };

        // Add transceivers (modern approach - replaces deprecated offerToReceiveVideo)
        this.peerConnection.addTransceiver('video', { direction: 'recvonly' });

        // Create and send offer
        const offer = await this.peerConnection.createOffer();
        await this.peerConnection.setLocalDescription(offer);

        // Send offer to go2rtc
        if (this.webrtcWebSocket) {
          this.webrtcWebSocket.send(JSON.stringify({
            type: 'webrtc/offer',
            value: offer.sdp,
          }));
        }
      };

      this.webrtcWebSocket.onerror = (error) => {
        console.error('WebSocket error:', error);
        this.updateAdaptiveStatus('WebSocket connection failed');
      };

      this.webrtcWebSocket.onclose = () => {
        console.log('WebSocket closed');
        this.updateAdaptiveStatus('WebSocket disconnected');
      };

      this.webrtcWebSocket.onmessage = async (event) => {
        const data = JSON.parse(event.data);

        if (data.type === 'webrtc/answer') {
          if (this.peerConnection) {
            await this.peerConnection.setRemoteDescription({
              type: 'answer',
              sdp: data.value,
            });
            console.log('Received WebRTC answer from go2rtc');
          }
        } else if (data.type === 'webrtc/candidate') {
          if (this.peerConnection && data.value) {
            await this.peerConnection.addIceCandidate({
              candidate: data.value,
              sdpMid: '0',
            });
          }
        } else if (data.type === 'error') {
          console.error('go2rtc error:', data.value);
          this.updateAdaptiveStatus(`Error: ${data.value}`);
        }
      };

    } catch (error) {
      console.error('Failed to setup WebRTC:', error);
      this.updateAdaptiveStatus('Failed to setup WebRTC connection');
    }
  }

  private teardownWebRTC(): void {
    if (this.adaptiveController) {
      this.adaptiveController.detach();
    }

    if (this.peerConnection) {
      this.peerConnection.close();
      this.peerConnection = null;
    }

    if (this.webrtcWebSocket) {
      this.webrtcWebSocket.close();
      this.webrtcWebSocket = null;
    }

    // Switch back to MSE
    const streamKey = `${this.selectedCamera}-${this.selectedQuality}`;
    const webrtcStream = this.webrtcStreams[streamKey];
    const video = this.container.querySelector('#mse-player') as HTMLVideoElement;
    if (video) {
      const mseUrl = `http://${window.location.hostname}:1984/api/stream.mp4?src=${webrtcStream}`;
      video.src = mseUrl;
      video.load();
      video.play().catch(err => console.warn('Autoplay prevented:', err));
    }
  }

  private updateBitrateDisplay(bitrate: number): void {
    const bitrateValue = this.container.querySelector('#bitrate-value') as HTMLElement;
    const bitrateSlider = this.container.querySelector('#bitrate-slider') as HTMLInputElement;
    const currentBitrate = this.container.querySelector('#current-bitrate') as HTMLElement;

    if (bitrateValue) {
      bitrateValue.textContent = `${bitrate} kbps`;
    }

    if (bitrateSlider) {
      bitrateSlider.value = bitrate.toString();
    }

    if (currentBitrate) {
      currentBitrate.textContent = bitrate.toString();
    }
  }

  private updateAdaptiveStatus(status: string): void {
    const adaptiveStatus = this.container.querySelector('#adaptive-status') as HTMLElement;
    if (adaptiveStatus) {
      adaptiveStatus.textContent = status;
      adaptiveStatus.style.display = 'block';
    }
  }

  public onDataUpdate(data: SensorData): void {
    // Update current bitrate from telemetry
    if (data.camera && data.camera.streams && this.isActive) {
      const cameraId = this.selectedCamera === 'front' ? 0 : 1;

      // Find the main stream for the selected camera (camera 0 = streams 0,1; camera 1 = streams 2,3)
      const mainStreamId = cameraId * 2;
      const stream = data.camera.streams.find(s => s.id === mainStreamId);

      if (stream && stream.bitrate_kbps) {
        const currentBitrate = this.container.querySelector('#current-bitrate') as HTMLElement;
        const bitrateStatus = this.container.querySelector('#bitrate-status') as HTMLElement;

        if (currentBitrate && bitrateStatus) {
          currentBitrate.textContent = stream.bitrate_kbps.toString();
          bitrateStatus.style.display = 'block';
        }
      }
    }
  }

  public dispose(): void {
    this.onDeactivate();
  }
}
