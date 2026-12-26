# Meta Wearables DAT Guidance

Meta Wearables DAT evolves quickly. Verify current APIs before implementation and record the documentation version/date used.

## Required agent workflow
1. Read the current Android DAT setup/integration documentation.
2. Use Meta's repo-native agent guidance/plugin if available.
3. Connect to the Wearables MCP endpoint: `https://mcp.developer.meta.com/wearables`.
4. Use `search_dat_docs` for current Android setup, registration, voice invocation, audio routing, session lifecycle, Developer Mode, permissions, and testing guidance.
5. Inspect the existing Android project before editing.
6. Make the smallest working DAT change first and test it.

## Confirmed design needs
Meta Home needs:
- Ray-Ban Meta Gen 2 support;
- Android integration;
- registration/connection with the glasses;
- voice invocation / launch if supported as documented at implementation time;
- microphone input through the currently documented supported audio path;
- audio output/confirmation through the glasses;
- clean session/resource release.

## Current launch phrase

The Android app tells the wearer to say **"Hey Meta, open Haven"**. Meta AI matches the Wearables Developer Center product-listing app name, so that listing must be **Haven** before this phrase can launch Meta Home. Current Meta voice-invocation documentation (checked 2026-12-22) still describes the vendor phrase as **"Hey Meta, start {YOUR APP NAME}"**. Whether Meta AI also accepts **open Haven** is unverified on the glasses. After renaming the listing, create a new integration version, assign it to the testing channel, and register the app again.

## Current Android integration status

The Android client uses `mwdat-core` and `mwdat-speech` 1.1.1. Registration, voice invocation, device-session state, and final speech transcription are wired through the current documented Android APIs. Recognized text still passes through `PhraseNormalizer`; only allow-listed action IDs reach the Meta Home API. DAT analytics and crash reporting are opted out in the Android manifest.

This implementation raises Android `minSdk` to 29 (Android 10), matching the current DAT requirements and the Speech artifact manifest.

Meta currently documents Voice Invocation as experimental and Speech as development/Beta only; neither is supported in production release channels. Google Play internal testing does not grant access to Meta DAT Beta features. Test using Meta AI Developer Mode or the Meta Wearables Developer Center's private Beta release channel.

For Developer Mode builds, Gradle uses `0` for the DAT application ID and client token by default. For a Developer Center release-channel build, supply `MWDAT_APPLICATION_ID` and `MWDAT_CLIENT_TOKEN` as build environment variables; do not commit those values.

The signed release build maps these values from protected CI variables of the same names. It fails before bundling if either value is missing, unresolved, or still `0`. Configure both variables in CI without adding their values to YAML or repository files. The ordinary debug build intentionally keeps the Developer Mode defaults.

To build the Android debug APK locally on Windows, run `.\scripts\Build-AndroidDebug.ps1`. It runs unit tests and assembles `android\app\build\outputs\apk\debug\app-debug.apk`; pass `-SkipTests` to only assemble. Pass `-Deploy` to install that APK on the connected phone with `adb install -r -t`. If more than one device is connected, pass `-DeviceSerial`. Deploy refuses a Developer Mode build, because installing it replaces the registered Meta AI app. Pass `-AllowDeveloperMode` only when that replacement is intentional. Gradle uses Developer Mode defaults (`0`) for MWDAT values unless the corresponding environment variables are set.

To build against a Developer Center testing version, copy `local.config.example.json` to the repository root as `local.config.json`, then enter the Developer Center application ID and client token in that file. The root `local.config.json` is ignored by Git; keep it private and do not commit or share it. Run `.\scripts\Build-AndroidDebug.ps1 -UseDeveloperCenterConfig -Deploy` to load those values and install the APK. If the config file is absent, the script retains its masked interactive prompts. Use `-ConfigPath <path>` to specify a different config file.

Before using Developer Center values, confirm the Android package configuration matches Meta Home. The Developer Center App Signature must match the certificate of the installed app. A debug install uses the debug certificate. A Play install uses the Play app-signing certificate, not the upload certificate. Meta AI compares that signature when it launches the app. Keep Meta AI Developer Mode on for the developer account. The integration is listed under Settings, App connections, Developer mode apps. Earlier physical tests used the listing name Possum. The app now instructs **Hey Meta, open Haven**, which requires the Developer Center listing name Haven. After installing the Play build, open Meta Home and follow its registration prompts.

On 2026-12-15 the operator confirmed that path: the Google Play internal-testing app, Meta AI Developer Mode on, then the prompts in the Meta Home app. He reported that it worked.

To capture a startup log to a timestamped text file, run `.\scripts\Capture-AndroidVoiceLogs.ps1`. Use `-Live` to follow the `MetaHomeVoice` tag until you press Ctrl+C, or `-OutputPath .\voice-debug.txt` to choose a file. By default, logs are saved under `%TEMP%\MetaHome`.

## Voice invocation diagnostics

The Android client writes privacy-safe DAT lifecycle events to the `MetaHomeVoice` Logcat tag. It does not log recognized speech, credentials, or provider responses. To capture the app-side handoffs on a connected device:

If Meta Home is not registered or no longer appears in Meta AI's Developer mode apps, tap **Connect Meta Home in Meta AI** in Meta Home to start the documented DAT registration flow.

```powershell
adb logcat -c
adb logcat -v time -s MetaHomeVoice:I
```

For a cold voice launch, force-stop the app before starting Logcat, then say the launch phrase while Logcat is already following. The capture helper starts the app with `adb monkey`, so raw Logcat is preferable when checking the incoming launch intent:

```powershell
adb shell am force-stop com.cwhateverc.metahome
adb logcat -c
adb logcat -v threadtime -s MetaHomeVoice:V
```

Look for `activity_created; voice_invocation=true` or `activity_new_intent; voice_invocation=true`, then `launch_app_invocation_received`, `launch_app_invocation_acknowledged=true`, `device_session_state=STARTED`, `speech_state=STARTED`, `ready_greeting_requested` when the Settings greeting is on, `final_transcription_received`, `phrase_action_match=true`, and `action_result=accepted`. `voice_invocation=true` proves the activity received a voice-origin launch intent; it does not prove the voice-invocation stream delivered or acknowledged the invocation.

The Android voice-invocation stream starts automatically when created. Current DAT documentation defines `voice_stream_state=STOPPED` as either not started or having no active devices connected. `wearable_link_state=DISCONNECTED` means DAT has no active app-to-wearable link and cannot service SDK operations; it does not, by itself, prove the glasses are disconnected in the Meta AI app. `wearable_device_count` counts known devices, not connected devices. The first missing event identifies the handoff to investigate. `action_result=accepted` means the Meta Home API accepted the request; confirm the device's physical state separately. Device logging reports connection state but never device identifiers. DAT errors are logged with their error descriptions. This app tag cannot show Meta AI's name matching; capture unfiltered Logcat separately when diagnosing whether Meta AI routed the spoken app name.

Vendor semantics were checked against Android DAT documentation v1.1 on 2026-12-15: [Voice Invocation guide](https://wearables.developer.meta.com/docs/develop/dat/voice-invocations), [SessionState](https://wearables.developer.meta.com/docs/reference/android/dat/1.1/com_meta_wearable_dat_core_voiceinvocations_types_sessionstate), and [LinkState](https://wearables.developer.meta.com/docs/reference/android/dat/1.1/com_meta_wearable_dat_core_types_linkstate). Those pages say Meta AI launches or foregrounds the app and that the voice stream is app-scoped. They do not document locked-screen behavior. Meta Home keeps the stream in the application process, acknowledges `LaunchApp` there, and starts DAT speech only after that acknowledgment. When the ready greeting is on, Haven then says "Ready" and starts listening after that prompt. Settings can turn the greeting off. A short foreground service and partial wake lock run only during the command, including the spoken reply and one follow-up listening window, so the phone CPU can stay awake with the screen off. The activity does not request `turnScreenOn` or `showWhenLocked`. If the keyguard is locked when the voice intent arrives, the activity moves itself to the back. Meta's own activity start can still light the screen; that is outside this app. On 2026-12-15 the operator confirmed this path: phone locked, screen off, “Hey Meta, start Possum,” then “turn on kitchen.” A command still needs Meta AI to start the process.

### Current physical Beta test (2026-12-15)

- The operator reports that DAT registration succeeded and saying **“Hey Meta, start Possum”** opens the local Meta Home debug APK.
- The Wearables Developer Center shows integration version `6.0.0` as **Ready** and published to **Beta**. Voice Invocation is enabled in the project configuration.
- The local build reports `dat_dev_mode=false` and `registration_state=REGISTERED`.
- In the 09:29:30 Logcat capture, the activity received a voice-origin intent (`voice_invocation=true` and `voice_invocation_intent_received`), but `voice_stream_state=STOPPED` and both known devices reported `wearable_link_state=DISCONNECTED`.
- The capture contains no `launch_app_invocation_received`, invocation acknowledgment, device-session start, microphone permission result, `speech_state=STARTED`, transcription, phrase match, or action result. The phone UI remains at “Connecting to your glasses...”; Meta AI reports that it cannot send the command. The operator confirms the UI never reaches “Listening for a supported home command...”.

This validates Beta registration and voice-triggered app launch only. Speech, allow-listed action execution, and end-to-end physical home control remain unvalidated. Do not change backend/action mapping based on this evidence; the command has not reached those layers.

### Bluetooth permission check (2026-12-15, 09:45–09:49)

The 09:45 voice launch on the installed debug APK repeated the same handoff: `registration_state=REGISTERED`, `voice_invocation_intent_received`, `voice_stream_state=STOPPED`, and `wearable_link_state=DISCONNECTED`. No `LaunchApp` callback was logged. Meta’s voice-invocation guide (updated 2026-12-03) says an unanswered invocation leaves Meta AI waiting, which matches the spoken “Possum is not responding.”

The same process log shows DAT failing inside `Wearables.initialize` with `SecurityException: Need android.permission.BLUETOOTH_CONNECT permission` from `BluetoothDeviceDetection`. `adb dumpsys package` showed `BLUETOOTH_CONNECT` declared and `granted=false`. Meta’s Android integration guide lists `BLUETOOTH_CONNECT` as a Device Access Toolkit runtime permission, and the Mock Device Kit test guide grants it with `pm grant` before exercising the SDK.

After `pm grant com.cwhateverc.metahome android.permission.BLUETOOTH_CONNECT`, force-stop, and a normal launch, Logcat showed `wearable_link_state=CONNECTED` and `voice_stream_state=STARTED`. That launch was not a voice invocation, so `LaunchApp` acknowledgment, Speech, and action execution are still untested. The next voice attempt on this installed APK can use the granted permission. A later install must request `BLUETOOTH_CONNECT` before `Wearables.initialize`, because the SDK reads bonded devices during initialization.

As of 2026-12-12, Meta's current DAT hardware requirements list Ray-Ban Meta Gen 1 and Gen 2, but do not specifically list Ray-Ban Meta Gen 3. Gen 3 compatibility remains unverified and must not be claimed without current vendor confirmation and physical testing.

As of 2026-12-12, Meta requires developer-account verification and a designated test account for Developer Mode. Organization verification is required to assign a version to a private release channel.

## Do not infer
The coding agent must not guess:
- SDK class/method names;
- manifest entries;
- package repositories/versions;
- callback schemes;
- required permissions;
- background-execution behavior;
- whether invocation carries arbitrary follow-up text;
- physical-device behavior not tested on the operator's glasses.

## Primary official references
- https://wearables.developer.meta.com/docs/develop/dat/getting-started-toolkit/
- https://wearables.developer.meta.com/docs/develop/dat/build-integration-android/
- https://wearables.developer.meta.com/docs/develop/dat/voice-invocations/
- https://wearables.developer.meta.com/docs/develop/dat/microphones-and-speakers/
- https://mcp.developer.meta.com/wearables
- https://github.com/facebook/meta-wearables-dat-android

## Wearables Developer Center account/project responsibilities
Meta Home requires a Meta Wearables Developer Center project for the wearable integration lifecycle. The current official documentation describes the Developer Center as managing integration projects, mobile-app configuration, permissions, versions, and release channels.

Project integration requirements to verify/configure:
- Project/app name: `Haven`. That listing name is the glasses launch keyword. The Android app and Google Play listing remain `Meta Home`.
- Android mobile app configuration/package identity.
- Wearables Application ID for registration outside Developer Mode.
- Permission configuration/justification required by the implemented capabilities. Current Meta documentation identifies camera, microphone, and voice invocation among available permissions.
- A new integration version after relevant project/configuration changes when required by Meta's current version/release-channel flow.
- Private release channel for controlled wearable-integration testing when moving beyond Developer Mode.

Developer Mode remains useful for unpublished testing, but it is not the production identity/distribution model.

Voice Invocation testing also requires enabling Voice Invocation under Experimental capabilities and creating a new integration version assigned to a testing channel. Speech requires the Beta/development channel and the Meta AI app microphone permission flow.

## Device-family design
The Android project must be structured so Gen 2 and Display can share core registration/network/home-control logic. Display-only code should remain behind a capability boundary/module so Gen 2 does not depend on a visual surface.
