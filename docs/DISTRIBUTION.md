# Distribution and Release Model

## Three systems, three responsibilities

### Google Play Console
Google Play distributes the **Meta Home Android app binary** to the Android phone. The intended release destination is the **internal testing track**. Do not commit AABs or APKs to Git; Play is the install path for testers.

### GitHub source mirror
The public GitHub repository is a sanitized source mirror. Testers install the Android app from Google Play internal testing.

Release requirements to verify/configure:
- one-time Play Console app setup;
- Play App Signing, as required for new apps;
- internal tester account/list;
- signed Android App Bundle;
- increasing `versionCode` for each update;
- a Play Console service account, used by Gradle Play Publisher for the signed Android release.


### Meta Wearables Developer Center
Meta Wearables Developer Center manages the **wearable integration**, not installation of the Android APK/AAB.

Responsibilities include:
- Meta Home wearable project;
- Android mobile app configuration;
- Wearables Application ID for registration outside Developer Mode;
- capability permissions relevant to the implementation;
- product/app name and icon (glasses listing name Haven; Play/Android name Meta Home);
- integration versions;
- private release channels/testers.

Developer Mode supports unpublished testing. Release channels are the controlled wearable-integration distribution mechanism when the project progresses beyond local Developer Mode testing.

## Desired automated release flow

```mermaid
flowchart TD
    MAIN[Merge to main] --> SERVER_CI[Backend/container pipeline]
    MAIN --> ANDROID_CI[Android app pipeline]
    ANDROID_CI --> AAB[Signed Android AAB]
    SERVER_CI --> PIART[Versioned Pi artifact]
    SERVER_CI --> GH[GitHub source mirror]
    ANDROID_CI --> GH
    AAB --> PLAY[Google Play internal testing]
    PLAY --> PHONE[Android phone]
    PIART --> AZART[CI artifact]
    AZART --> UPDATE[meta-home-update on Pi]
    UPDATE --> PI[Raspberry Pi Meta Home]
    META[Meta Wearables Developer Center] --> PHONE
    PHONE --> GLASSES[Meta glasses]
```

## Version compatibility
Phone and Pi versions should expose/report both product version and API compatibility version. A newer phone should not blindly rely on an incompatible Pi API, and vice versa.

Suggested independent version concepts:
- Android versionName/versionCode
- Pi build/release version
- Meta Home HTTP API version (`v1`)
- Meta Wearables integration version/release channel

Do not assume these four values advance together.
