(function () {
    const WORKLET_CODE = `
class OrvioMicProcessor extends AudioWorkletProcessor {
    constructor() {
        super();
        this._buf = new Float32Array(2048);
        this._idx = 0;
    }
    process(inputs) {
        const input = inputs[0];
        if (input && input[0] && input[0].length > 0) {
            const ch = input[0];
            for (let i = 0; i < ch.length; i++) {
                this._buf[this._idx++] = ch[i];
                if (this._idx >= this._buf.length) {
                    this.port.postMessage(this._buf);
                    this._buf = new Float32Array(2048);
                    this._idx = 0;
                }
            }
        }
        return true;
    }
}
registerProcessor('orvio-mic-processor', OrvioMicProcessor);
`;

    function downsampleTo16kPCMBase64(float32Array, inputSampleRate) {
        let samples = float32Array;
        const targetRate = 16000;
        if (inputSampleRate !== targetRate && inputSampleRate > 0) {
            const ratio = inputSampleRate / targetRate;
            const outLen = Math.max(1, Math.floor(float32Array.length / ratio));
            samples = new Float32Array(outLen);
            for (let i = 0; i < outLen; i++) {
                const start = Math.floor(i * ratio);
                const end = Math.min(float32Array.length, Math.floor((i + 1) * ratio));
                let sum = 0;
                let count = 0;
                for (let j = start; j < end; j++) {
                    sum += float32Array[j];
                    count++;
                }
                samples[i] = count > 0 ? (sum / count) : float32Array[start];
            }
        }

        const pcm = new Int16Array(samples.length);
        for (let i = 0; i < samples.length; i++) {
            const clamped = Math.max(-1, Math.min(1, samples[i]));
            pcm[i] = clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff;
        }

        const bytes = new Uint8Array(pcm.buffer);
        let binary = '';
        const chunkSize = 0x8000;
        for (let i = 0; i < bytes.length; i += chunkSize) {
            binary += String.fromCharCode.apply(null, bytes.subarray(i, i + chunkSize));
        }
        return btoa(binary);
    }

    function decodePCM16Base64ToFloat32(base64Str) {
        const binary = atob(base64Str);
        const len = binary.length;
        const bytes = new Uint8Array(len);
        for (let i = 0; i < len; i++) {
            bytes[i] = binary.charCodeAt(i);
        }
        const int16 = new Int16Array(bytes.buffer, 0, Math.floor(bytes.byteLength / 2));
        const float32 = new Float32Array(int16.length);
        for (let i = 0; i < int16.length; i++) {
            float32[i] = int16[i] / 32768.0;
        }
        return float32;
    }

    function parseSampleRate(mimeType, fallback) {
        if (!mimeType) return fallback;
        const m = String(mimeType).match(/rate=(\d+)/i);
        return m ? parseInt(m[1], 10) : fallback;
    }

    class OrvioVoiceLiveClient {
        constructor(callbacks) {
            this.cb = callbacks || {};
            this.ws = null;
            this.mediaStream = null;
            this.inputCtx = null;
            this.inputAnalyser = null;
            this.outputCtx = null;
            this.gainNode = null;
            this.outputAnalyser = null;
            this.workletNode = null;
            this.scriptNode = null;
            this.muted = false;
            this.running = false;
            this.nextPlayTime = 0;
            this.activeSources = new Set();
            this.inputLevel = 0;
            this.levelTimer = null;
            this.pingTimer = null;
        }

        _emitState(state) {
            if (typeof this.cb.onState === 'function') this.cb.onState(state);
        }

        _emitError(message) {
            if (typeof this.cb.onError === 'function') this.cb.onError(message);
        }

        async start(sessionID) {
            if (this.running) return;
            this.running = true;
            this._emitState('connecting');

            if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
                const msg = (window.OrvioI18n ? window.OrvioI18n.t('The browser blocks microphone access on insecure origins. Please open the app over HTTPS (e.g., https://your-domain.com) or localhost.') : 'The browser blocks microphone access on insecure origins. Please open the app over HTTPS (e.g., https://your-domain.com) or localhost.');
                this._emitState('error');
                this._emitError(msg);
                this.running = false;
                return;
            }

            try {
                this.mediaStream = await navigator.mediaDevices.getUserMedia({
                    audio: {
                        echoCancellation: true,
                        noiseSuppression: true,
                        autoGainControl: true,
                        channelCount: 1
                    }
                });
            } catch (err) {
                const reason = err && err.name === 'NotAllowedError'
                    ? (window.OrvioI18n ? window.OrvioI18n.t('Microphone permission was denied by the browser. Please allow microphone access and try again.') : 'Microphone permission was denied by the browser. Please allow microphone access and try again.')
                    : ((window.OrvioI18n ? window.OrvioI18n.t('Could not start microphone: ') : 'Could not start microphone: ') + (err && err.message ? err.message : err));
                this._emitState('error');
                this._emitError(reason);
                this.stop();
                return;
            }

            try {
                const AudioCtx = window.AudioContext || window.webkitAudioContext;
                this.outputCtx = new AudioCtx({ sampleRate: 24000 });
            } catch (_) {
                const AudioCtx = window.AudioContext || window.webkitAudioContext;
                this.outputCtx = new AudioCtx();
            }

            if (this.outputCtx.state === 'suspended') {
                await this.outputCtx.resume().catch(() => {});
            }

            this.gainNode = this.outputCtx.createGain();
            this.gainNode.gain.value = 1.0;
            this.outputAnalyser = this.outputCtx.createAnalyser();
            this.outputAnalyser.fftSize = 256;
            this.gainNode.connect(this.outputAnalyser);
            this.outputAnalyser.connect(this.outputCtx.destination);
            this.nextPlayTime = this.outputCtx.currentTime;

            const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
            const wsURL = `${proto}//${window.location.host}/ws/voice/live?session_id=${encodeURIComponent(sessionID || '')}`;
            this.ws = new WebSocket(wsURL);

            this.ws.onmessage = async (event) => {
                let data;
                try {
                    data = JSON.parse(event.data);
                } catch (_) {
                    return;
                }
                if (!this.running) return;

                switch (data.type) {
                    case 'ready':
                        await this._startMicCapture();
                        this._startMeters();
                        this._emitState('listening');
                        break;

                    case 'audio':
                        this._playPCMChunk(data.data, parseSampleRate(data.mime_type, 24000));
                        this._emitState('speaking');
                        break;

                    case 'interrupted':
                        this.interrupt();
                        this._emitState('listening');
                        break;

                    case 'transcript':
                        if (typeof this.cb.onTranscript === 'function') {
                            this.cb.onTranscript(data.role, data.text || '', data.full || '');
                        }
                        break;

                    case 'tool_status':
                        if (typeof this.cb.onToolStatus === 'function') {
                            this.cb.onToolStatus(data.title || '', data.tool || '');
                        }
                        if (data.title) {
                            this._emitState('thinking');
                        }
                        break;

                    case 'chat_synced':
                        if (typeof this.cb.onChatSynced === 'function') {
                            this.cb.onChatSynced(data.session_id || '');
                        }
                        break;

                    case 'turn_complete':
                        if (this.activeSources.size === 0) {
                            this._emitState('listening');
                        }
                        break;

                    case 'error':
                        this._emitState('error');
                        this._emitError(data.message || (window.OrvioI18n ? window.OrvioI18n.t('A voice connection error occurred.') : 'A voice connection error occurred.'));
                        break;
                }
            };

            this.ws.onerror = () => {
                if (this.running) {
                    this._emitState('error');
                    this._emitError(window.OrvioI18n ? window.OrvioI18n.t('Live voice stream disconnected from the server.') : 'Live voice stream disconnected from the server.');
                }
            };

            this.ws.onclose = (ev) => {
                const wasRunning = this.running;
                this.stop(true);
                if (wasRunning && typeof this.cb.onClose === 'function') {
                    this.cb.onClose({ code: ev ? ev.code : 0, reason: ev ? ev.reason : '' });
                }
            };

            this.pingTimer = setInterval(() => {
                if (this.ws && this.ws.readyState === WebSocket.OPEN) {
                    this.ws.send(JSON.stringify({ type: 'ping' }));
                }
            }, 20000);
        }

        async _startMicCapture() {
            if (!this.mediaStream || this.inputCtx) return;

            const AudioCtx = window.AudioContext || window.webkitAudioContext;
            try {
                this.inputCtx = new AudioCtx({ sampleRate: 16000 });
            } catch (_) {
                this.inputCtx = new AudioCtx();
            }
            if (this.inputCtx.state === 'suspended') {
                await this.inputCtx.resume().catch(() => {});
            }

            const source = this.inputCtx.createMediaStreamSource(this.mediaStream);
            try {
                this.inputAnalyser = this.inputCtx.createAnalyser();
                this.inputAnalyser.fftSize = 64;
                this.inputAnalyser.smoothingTimeConstant = 0.72;
                source.connect(this.inputAnalyser);
            } catch (_) {
                this.inputAnalyser = null;
            }
            const sampleRate = this.inputCtx.sampleRate || 16000;

            const handleFloatChunk = (chunk) => {
                if (!this.running || !this.ws || this.ws.readyState !== WebSocket.OPEN) return;

                let sumSq = 0;
                for (let i = 0; i < chunk.length; i++) {
                    sumSq += chunk[i] * chunk[i];
                }
                const rms = Math.sqrt(sumSq / Math.max(1, chunk.length));
                this.inputLevel = this.muted ? 0 : Math.min(1, rms * 4.5);

                if (this.muted) return;
                const b64 = downsampleTo16kPCMBase64(chunk, sampleRate);
                this.ws.send(JSON.stringify({ type: 'audio', data: b64 }));
            };

            if (this.inputCtx.audioWorklet) {
                try {
                    const blob = new Blob([WORKLET_CODE], { type: 'application/javascript' });
                    const blobURL = URL.createObjectURL(blob);
                    await this.inputCtx.audioWorklet.addModule(blobURL);
                    URL.revokeObjectURL(blobURL);

                    this.workletNode = new AudioWorkletNode(this.inputCtx, 'orvio-mic-processor');
                    this.workletNode.port.onmessage = (e) => handleFloatChunk(e.data);
                    const silentGain = this.inputCtx.createGain();
                    silentGain.gain.value = 0;
                    source.connect(this.workletNode);
                    this.workletNode.connect(silentGain);
                    silentGain.connect(this.inputCtx.destination);
                    return;
                } catch (_) {
                    // Fallback cleanly to ScriptProcessorNode if AudioWorklet fails
                }
            }

            this.scriptNode = this.inputCtx.createScriptProcessor(4096, 1, 1);
            this.scriptNode.onaudioprocess = (e) => {
                const ch = e.inputBuffer.getChannelData(0);
                handleFloatChunk(new Float32Array(ch));
            };
            const silentGain = this.inputCtx.createGain();
            silentGain.gain.value = 0;
            source.connect(this.scriptNode);
            this.scriptNode.connect(silentGain);
            silentGain.connect(this.inputCtx.destination);
        }

        _playPCMChunk(base64Str, sampleRate) {
            if (!base64Str || !this.outputCtx || !this.gainNode) return;
            if (this.outputCtx.state === 'suspended') {
                this.outputCtx.resume().catch(() => {});
            }

            const float32 = decodePCM16Base64ToFloat32(base64Str);
            if (float32.length === 0) return;

            const audioBuf = this.outputCtx.createBuffer(1, float32.length, sampleRate || 24000);
            audioBuf.getChannelData(0).set(float32);

            const src = this.outputCtx.createBufferSource();
            src.buffer = audioBuf;
            src.connect(this.gainNode);

            const now = this.outputCtx.currentTime;
            if (this.nextPlayTime < now) {
                this.nextPlayTime = now + 0.03;
            }
            const startAt = this.nextPlayTime;
            this.nextPlayTime = startAt + audioBuf.duration;

            this.activeSources.add(src);
            src.onended = () => {
                this.activeSources.delete(src);
                if (this.activeSources.size === 0 && this.running) {
                    this._emitState('listening');
                }
            };
            src.start(startAt);
        }

        _startMeters() {
            if (this.levelTimer) clearInterval(this.levelTimer);
            const outBuf = this.outputAnalyser ? new Uint8Array(this.outputAnalyser.frequencyBinCount) : null;
            const outFreq = this.outputAnalyser ? new Uint8Array(this.outputAnalyser.frequencyBinCount) : null;
            const inFreq = this.inputAnalyser ? new Uint8Array(this.inputAnalyser.frequencyBinCount) : null;

            const shapeBars = (freqArr, baseLevel, phase) => {
                const bars = new Array(9);
                const sym = [0.42, 0.65, 0.85, 0.96, 1.0, 0.96, 0.85, 0.65, 0.42];
                for (let i = 0; i < 9; i++) {
                    const dist = Math.abs(i - 4);
                    let mag = 0.16 + 0.08 * Math.sin(phase + i * 0.75);
                    if (freqArr && freqArr.length > 0 && baseLevel > 0.025) {
                        const binIdx = Math.min(freqArr.length - 1, dist * 3 + 1);
                        const binVal = (freqArr[binIdx] || 0) / 255.0;
                        mag = Math.min(1, Math.max(0.18, (binVal * 0.85 + baseLevel * 0.75) * sym[i]));
                    } else if (baseLevel > 0.025) {
                        const wave = 0.72 + 0.28 * Math.sin(phase * 1.4 + i * 0.9);
                        mag = Math.min(1, Math.max(0.18, baseLevel * sym[i] * wave * 1.25));
                    }
                    bars[i] = Number(mag.toFixed(2));
                }
                return bars;
            };

            this.levelTimer = setInterval(() => {
                let outputLevel = 0;
                const speaking = this.activeSources.size > 0;
                if (this.outputAnalyser && outBuf && speaking) {
                    this.outputAnalyser.getByteTimeDomainData(outBuf);
                    let sumSq = 0;
                    for (let i = 0; i < outBuf.length; i++) {
                        const v = (outBuf[i] - 128) / 128;
                        sumSq += v * v;
                    }
                    outputLevel = Math.min(1, Math.sqrt(sumSq / outBuf.length) * 4);
                    if (outFreq) this.outputAnalyser.getByteFrequencyData(outFreq);
                } else if (this.inputAnalyser && inFreq && !this.muted) {
                    this.inputAnalyser.getByteFrequencyData(inFreq);
                }

                const phase = Date.now() / 220;
                const bars = speaking
                    ? shapeBars(outFreq, Math.max(outputLevel, 0.12), phase)
                    : shapeBars(inFreq, this.muted ? 0 : this.inputLevel, phase);

                if (typeof this.cb.onLevel === 'function') {
                    this.cb.onLevel({ input: this.inputLevel, output: outputLevel, bars });
                }
            }, 60);
        }

        setMuted(muted) {
            this.muted = !!muted;
            if (this.mediaStream) {
                this.mediaStream.getAudioTracks().forEach(t => { t.enabled = !this.muted; });
            }
        }

        interrupt() {
            for (const src of this.activeSources) {
                try { src.stop(); } catch (_) {}
            }
            this.activeSources.clear();
            if (this.outputCtx) {
                this.nextPlayTime = this.outputCtx.currentTime;
            }
        }

        sendText(text) {
            if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
            if (text && String(text).trim()) {
                this.ws.send(JSON.stringify({ type: 'text', text: String(text).trim() }));
            }
        }

        stop(fromCloseEvent) {
            this.running = false;
            if (this.levelTimer) {
                clearInterval(this.levelTimer);
                this.levelTimer = null;
            }
            if (this.pingTimer) {
                clearInterval(this.pingTimer);
                this.pingTimer = null;
            }
            this.interrupt();

            if (this.workletNode) {
                try { this.workletNode.disconnect(); } catch (_) {}
                this.workletNode = null;
            }
            if (this.scriptNode) {
                try { this.scriptNode.disconnect(); } catch (_) {}
                this.scriptNode = null;
            }
            if (this.mediaStream) {
                this.mediaStream.getTracks().forEach(t => { try { t.stop(); } catch (_) {} });
                this.mediaStream = null;
            }
            if (this.inputCtx) {
                try { this.inputCtx.close(); } catch (_) {}
                this.inputCtx = null;
            }
            this.inputAnalyser = null;
            if (this.outputCtx) {
                try { this.outputCtx.close(); } catch (_) {}
                this.outputCtx = null;
            }
            if (!fromCloseEvent && this.ws) {
                try { this.ws.close(); } catch (_) {}
            }
            this.ws = null;
        }
    }

    window.OrvioVoiceLiveClient = OrvioVoiceLiveClient;
})();
