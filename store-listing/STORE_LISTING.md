# Meta Home - Google Play Store Listing

## App identity
- Play / Android app name: Meta Home
- Glasses launch name: Haven
- Android package: `com.cwhateverc.metahome`
- Release target: Google Play internal testing track
- Primary language: English (United States)
- Play Console website: https://github.com/cillroy/meta-home

The Android launcher and Play listing use **Meta Home**. Meta AI matches the Wearables Developer Center product-listing app name, which is **Haven**. After glasses registration, Meta Home tells the wearer to say **"Hey Meta, open Haven"**. Current Meta voice-invocation documentation (checked 2026-12-24) describes the vendor phrase as **"Hey Meta, start {YOUR APP NAME}"**. Whether Meta AI also accepts **open Haven** is unverified on the glasses.

## Short description
Hands-free Alexa home control from supported Meta glasses.

## Full description
Meta Home is a personal Android companion for supported Meta AI glasses. Keep the phone in your pocket, launch the app from the glasses, and speak an approved home command.

On the glasses, say "Hey Meta, open Haven" after Meta Home is registered in the Meta AI app. Haven is the glasses launch name. The Android app is Meta Home.

**Voice-first home control**
Speak a saved command such as turning on porch lights or running a routine. Meta Home matches the phrase to an allow-listed action and plays a short confirmation when the action finishes.

**Works with the Alexa setup you already use**
Meta Home sends approved actions to your home server, which asks Alexa to run the matching device command or routine. Devices already available through Alexa, including SmartThings devices linked in Alexa, can be used without rebuilding your smart home in another app.

**Your own home server**
Meta Home talks to a small server you run at home. Setup instructions and source for that server are at https://github.com/cillroy/meta-home. You can build it yourself or run versioned images from a registry you configure. The phone can reach that server on Wi-Fi or cellular data through a secure Cloudflare connection. The phone app does not talk to Alexa directly.

**Allow-listed commands only**
The app and glasses can run only the actions you enable on the home server. Unknown phrases fail closed. Lock, unlock, open, and close stay off until you enable them, and those actions ask for a spoken yes before Alexa runs.

Meta Home is an independent application and is not affiliated with or endorsed by Meta, Ray-Ban, Amazon, SmartThings, or Ring. Availability depends on those platforms, your glasses, and your home server.

## Meta Wearables Developer Center copy
- App name: Haven
- Short description (65 characters max): Hands-free Alexa home control from Meta glasses.
- About this app: use the Play full description above.

## Google Play image requirements
According to Google Play's current preview-asset documentation (checked 2026-12-24):
- App icon: 512 x 512 px, 32-bit PNG with alpha, maximum 1024 KB. Upload a full square; Play applies the mask.
- Feature graphic: 1024 x 500 px, JPEG or 24-bit PNG with no alpha.
- Phone screenshots: 2-8 images; PNG or JPEG, up to 8 MB each, with sides between 320 px and 3840 px. Prefer 1080 x 1920 portrait captures from the real app.

## Current asset set
- `images/icon-512x512.png` - Play Store icon.
- `images/icon-1024x1024.png` - source icon artwork.
- `images/feature-graphic.png` - 1024 x 500 feature graphic.
- `images/phone-01-home.png` - home screen.
- `images/phone-02-devices.png` - all devices / pin screen.
- `images/phone-03-settings.png` - settings, with connection secrets omitted.
- `images/phone-04-glasses.png` - glasses connection card on the home screen.

Use screenshots captured from the tested Android app. Upload only images that match the current app, omit camera screens, and keep credentials out of every listing image.

## Meta Wearables Developer Center
Exports at the Developer Center product-listing sizes are in `meta-developer-center/`. See that folder's README for which file goes in which field.

## Publishing caution
Google recommends that store assets accurately reflect the application's current functionality. Upload these real captures. After replacing Developer Center images or setting the listing name to Haven, create a new integration version and assign it to the testing channel.
