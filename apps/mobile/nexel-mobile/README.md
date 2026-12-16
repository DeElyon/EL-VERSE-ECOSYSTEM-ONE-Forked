# NEXEL Flutter app

Flutter app source foundation for the EL VERSE `nexel` arm. The old Expo manifest has been replaced by `pubspec.yaml`.

Use Flutter stable / Dart 3.9+ and `flutter pub get`. Configure the `SUPABASE_URL`, `SUPABASE_ANON_KEY`, and `ELVERSE_API_URL` build defines for the selected flavor before connecting auth and API flows. `ELVERSE_API_URL` should point to the shared API gateway (`http://localhost:10000` locally, or the deployed public gateway URL); the gateway routes requests to the internal services.

## Feature-first package layout

```text
lib/
  app/                         # Material app, go_router shell, NEXEL theme
  core/
    api/                       # Dio client and generated API adapters
    auth/                      # Session repository and secure storage
    realtime/                  # Feed, DM, and channel subscriptions
  features/
    auth/{data,presentation}/
    feed/{data,presentation}/
    composer/{data,presentation}/
    posts/{data,presentation}/
    profile/{data,presentation}/
    channels/{data,presentation}/
    messages/{data,presentation}/
    notifications/{data,presentation}/
    creator/{data,presentation}/
    subscriptions/{data,presentation}/
    settings/{data,presentation}/
  main.dart
```

## Screen ownership

The app shell owns `/feed`, `/explore`, `/notifications`, and `/profile/:username`. Feed rows belong
to the feed feature, not to the application shell. A post is identified by immutable server ID and
rendered through the post feature's repository. Channel and DM realtime subscriptions remain in
`core/realtime`, with private channel authorization supplied by the authenticated session.

## Offline and realtime rules

- Save composer drafts locally in Isar and restore them through an explicit draft provider.
- Voice notes are chunked, replayable, and limited to five minutes. Upload only after network,
  storage, and microphone permissions are granted.
- Feed updates, reactions, comments, and typing indicators are streams; optimistic UI transitions
  may be used only when a repository exposes rollback state.
- Push notification handlers verify the destination route and require a logged-in matching account
  before opening a post, chat, or creator dashboard.

## Accessibility

Use Material 3 semantics, minimum 44-pixel targets, Directional geometry, and non-color indicators
for reactions, status, verification, and moderation decisions. Respect text scaling and reduced motion.
