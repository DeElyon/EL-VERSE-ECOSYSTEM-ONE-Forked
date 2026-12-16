# ELITES Flutter app

Flutter app source foundation for the EL VERSE `elites` arm. The old Expo manifest has been replaced by `pubspec.yaml`.

Use Flutter stable / Dart 3.9+ and `flutter pub get`. Configure the `SUPABASE_URL`, `SUPABASE_ANON_KEY`, and `ELVERSE_API_URL` build defines for the selected flavor before connecting auth and API flows.

## Feature-first package layout

This is one Flutter app package. Features own their presentation and state, while shared network,
authentication, realtime, routing, and theme foundations stay under `core/` and `app/`.

```text
lib/
  app/                         # Material app, router, theme
  core/
    api/                       # Dio client and generated API adapters
    auth/                      # Supabase session repository
    realtime/                  # Private Supabase channel lifecycle
  features/
    auth/{data,presentation}/
    courses/{data,presentation}/
    player/{data,presentation}/
    mentor_ai/{data,presentation}/
    mentors/{data,presentation}/
    sessions/{data,presentation}/
    progress/{data,presentation}/
    certificates/{data,presentation}/
    notifications/{data,presentation}/
    profile/{data,presentation}/
    settings/{data,presentation}/
  main.dart                    # Bootstrap and ProviderScope
```

Each feature is a folder, not a separate package. A feature's view talks to its feature state
controller; controllers call repositories; repositories own Supabase/API access and map responses
to immutable feature models. Features do not import one another. Route IDs and the shared
foundation are the integration points. Generated Retrofit/Isar code stays next to its owning data
feature. Keep new screens out of app-wide `screens/`, `models/`, or `widgets/` buckets.

Suggested feature progression: auth and onboarding; course catalog/player/progress; mentor discovery
and session booking; certificates; notifications; profile/settings. Each surface should show loading,
empty, error, and offline states, and user-owned changes should subscribe to the corresponding
private `user:{id}` or `session:{id}` channel.
