# ELITES Flutter app

Flutter app source foundation for the EL VERSE `elites` arm. The old Expo manifest has been replaced by `pubspec.yaml`.

Use Flutter stable / Dart 3.9+ and `flutter pub get`. Configure the `SUPABASE_URL`, `SUPABASE_ANON_KEY`, and `ELVERSE_API_URL` build defines for the selected flavor before connecting auth and API flows. `ELVERSE_API_URL` should point to the shared API gateway (`http://localhost:10000` locally, or the deployed public gateway URL); the gateway routes requests to the internal services.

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

## Screen ownership map

| Route family | Feature | Primary providers/repositories |
| --- | --- | --- |
| `/`, `/onboarding`, `/login`, `/register`, `/verify` | `auth` | SessionRepository, secure token storage, auth state stream |
| `/home`, `/courses`, `/courses/:id` | `courses` | CourseCatalogRepository, rank gate policy |
| `/courses/:id/player` | `player` | LessonProgressRepository, offline content cache |
| `/mentor-ai` | `mentor_ai` | AI chat repository, SSE stream, tool approval state |
| `/mentors`, `/mentors/:id`, `/mentors/:id/book` | `mentors` | MentorDirectoryRepository, session booking repository |
| `/sessions`, `/sessions/:id` | `sessions` | SessionRepository, private session channel |
| `/progress`, `/certificates` | `progress`, `certificates` | RankProgressRepository, QR verification |
| `/profile`, `/notifications`, `/settings` | `profile`, `notifications`, `settings` | ProfileRepository, notification repository |

## State and data rules

- Riverpod 3-style providers own dependency injection; no `get_it`, `ChangeNotifier`, or direct
  Supabase writes in widgets.
- Each repository persists or writes through the EL VERSE API first, then exposes immutable state
  over a stream.
- Route guards derive authenticated state and rank eligibility from providers. Rank checks must
  repeat at the API boundary; mobile checks are never authorization.
- Offline drafts and downloaded theory use Isar. Sync conflicts are resolved by server timestamps
  and explicit user feedback.
- Secure storage holds refresh/session material only. Course media and notification data must never
  be placed in insecure shared preferences.

## Accessibility and responsive behavior

- Use `SafeArea`, `MediaQuery`, Material 3 navigation patterns, `Semantics`, and
  `OrdinalSortKey` for focus ordering.
- Navigation uses bottom destinations on compact screens and `NavigationRail` on wider screens.
- All primary targets are at least 44 logical pixels. Do not clamp text scaling or use
  `TextOverflow.ellipsis` to hide an important label.
- Every icon-only control has a tooltip and semantic label. Status never depends on color alone.

## Native integrations

- Face ID/fingerprint protection occurs after app resume and remains behind an injected auth
  service.
- FCM/APNs topics are private-user and session-channel scoped, never broadcast secrets.
- Deep links use verified app links and universal links, with unknown routes landing on `/not-found`.
- Background audio and offline downloads require a foreground-service/platform-media abstraction
  behind an injected service interface.

## Definition of done

Format and analyze the app, add widget/unit tests for rank and auth guards, verify compact and
wide layouts with text scaling, and exercise offline restore and realtime reconnect before release.
