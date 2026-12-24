# Future: Meta Ray-Ban Display + Ring Cameras

This is roadmap scope only. It must not delay the Gen 2 voice-control MVP.

## Product goal
Use the same Meta Home Android application with capability-driven behavior:
- Gen 2: voice home control and audio feedback.
- Display: voice home control plus visual UI.
- Future Display camera feature: choose an authorized Ring camera and view its feed on the glasses if the current APIs can be bridged reliably.

## Confirmed platform inputs to re-check at implementation time
- Meta documents Android Display integration through Device Access Toolkit and display sessions.
- Meta documents display UI components and video capability in current DAT documentation.
- Ring documents developer access to live video including WebRTC/RTSP.

## Unresolved proof
The project must prove the media path between an authorized Ring live stream and the current Meta Display media/display capability. Do not assume direct WebRTC/RTSP playback on glasses.

## Architectural rule
Ring integration belongs behind a camera provider abstraction so future providers are possible without coupling display UI to Ring-specific authorization/streaming code.
