import { VideoPresets } from 'livekit-client';

export const LIVEKIT_ROOM_OPTIONS = {
  adaptiveStream: true,
  dynacast: true,
  audioCaptureDefaults: {
    echoCancellation: true,
    noiseSuppression: true,
    autoGainControl: true,
  },
  videoCaptureDefaults: {
    resolution: VideoPresets.h720.resolution,
    frameRate: 30,
    facingMode: 'user',
  },
  publishDefaults: {
    simulcast: true,
    degradationPreference: 'maintain-framerate',
  },
};

export const LIVEKIT_CONNECT_OPTIONS = { maxRetries: 5 };
