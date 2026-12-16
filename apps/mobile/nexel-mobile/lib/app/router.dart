import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

const mobileBrand = 'NEXEL';
const mobileTabNames = ["Feed", "Explore", "Create", "Notifications", "Profile"];
const mobileTabIcons = [Icons.dynamic_feed,Icons.explore,Icons.add_box_outlined,Icons.notifications_none,Icons.person_outline];

final appRouter = GoRouter(initialLocation: '/', routes: [
  GoRoute(path: '/', builder: (context, state) => const MobileHomeScreen()),
  GoRoute(path: '/onboarding', builder: (context, state) => const LaunchRouteScreen(title: 'Welcome to NEXEL', subtitle: 'Choose interests and suggested creators.')),
  GoRoute(path: '/login', builder: (context, state) => const LaunchRouteScreen(title: 'Sign in', subtitle: 'Password or verified email sign-in.')),
  GoRoute(path: '/register', builder: (context, state) => const LaunchRouteScreen(title: 'Create account', subtitle: 'Join as a user, creator, business, or enterprise.')),
  GoRoute(path: '/onboarding/interests', builder: (context, state) => const LaunchRouteScreen(title: 'Your interests', subtitle: 'Personalize your feed and recommendations.')),
  GoRoute(path: '/feed', builder: (context, state) => const LaunchRouteScreen(title: 'Feed', subtitle: 'Realtime posts from people and channels you follow.')),
  GoRoute(path: '/explore', builder: (context, state) => const LaunchRouteScreen(title: 'Explore', subtitle: 'Trending topics, creators, and public channels.')),
  GoRoute(path: '/create', builder: (context, state) => const LaunchRouteScreen(title: 'Create post', subtitle: 'Text, image, code, poll, tags, and visibility.')),
  GoRoute(path: '/notifications', builder: (context, state) => const LaunchRouteScreen(title: 'Notifications', subtitle: 'Realtime reactions, comments, follows, and mentions.')),
  GoRoute(path: '/profile/:username', builder: (context, state) => LaunchRouteScreen(title: '@${state.pathParameters['username']}', subtitle: 'Posts, replies, media, likes, and follow controls.')),
  GoRoute(path: '/post/:id', builder: (context, state) => LaunchRouteScreen(title: 'Post ${state.pathParameters['id']}', subtitle: 'Post detail, reactions, and comments.')),
  GoRoute(path: '/post/:id/comments', builder: (context, state) => LaunchRouteScreen(title: 'Comments', subtitle: 'Realtime threaded conversation.')),
  GoRoute(path: '/messages', builder: (context, state) => const LaunchRouteScreen(title: 'Messages', subtitle: 'Realtime direct conversations.')),
  GoRoute(path: '/messages/:id', builder: (context, state) => LaunchRouteScreen(title: 'Chat ${state.pathParameters['id']}', subtitle: 'Typing, receipts, media, and online presence.')),
  GoRoute(path: '/channels', builder: (context, state) => const LaunchRouteScreen(title: 'Channels', subtitle: 'Discover and join community channels.')),
  GoRoute(path: '/channels/:slug', builder: (context, state) => LaunchRouteScreen(title: 'Channel ${state.pathParameters['slug']}', subtitle: 'Realtime channel feed and membership.')),
  GoRoute(path: '/creator', builder: (context, state) => const LaunchRouteScreen(title: 'Creator dashboard', subtitle: 'Subscribers, earnings, and payout status.')),
  GoRoute(path: '/creator/subscribers', builder: (context, state) => const LaunchRouteScreen(title: 'Subscribers', subtitle: 'Manage subscriptions and member access.')),
  GoRoute(path: '/creator/earnings', builder: (context, state) => const LaunchRouteScreen(title: 'Earnings', subtitle: 'Revenue, payouts, and Paystack settlement.')),
  GoRoute(path: '/settings', builder: (context, state) => const LaunchRouteScreen(title: 'Settings', subtitle: 'Privacy, notifications, security, and account.')),
]);

class MobileHomeScreen extends StatefulWidget { const MobileHomeScreen({super.key}); @override State<MobileHomeScreen> createState() => _MobileHomeScreenState(); }
class _MobileHomeScreenState extends State<MobileHomeScreen> { int index=0; @override Widget build(BuildContext context) { final tabs = mobileTabNames; return Scaffold(appBar: AppBar(title: Text(mobileBrand), actions:[IconButton(onPressed: (){}, icon: const Icon(Icons.notifications_none))]), body: SafeArea(child: Center(child: Column(mainAxisAlignment: MainAxisAlignment.center, children:[Icon(mobileTabIcons[index],size:42,color:Theme.of(context).colorScheme.primary),const SizedBox(height:16),Text(tabs[index],style:Theme.of(context).textTheme.headlineMedium),const SizedBox(height:8),const Text('Your account-connected workspace will appear here.')]))), bottomNavigationBar: NavigationBar(selectedIndex:index,onDestinationSelected:(v)=>setState(()=>index=v),destinations:[for(var i=0;i<tabs.length;i++)NavigationDestination(icon:Icon(mobileTabIcons[i]),label:tabs[i]) ])); }}

class LaunchRouteScreen extends StatelessWidget {
  const LaunchRouteScreen({super.key, required this.title, required this.subtitle});
  final String title;
  final String subtitle;
  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(title)),
    body: SafeArea(
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.forum_outlined, size: 48, color: Theme.of(context).colorScheme.primary),
              const SizedBox(height: 16),
              Text(title, textAlign: TextAlign.center, style: Theme.of(context).textTheme.headlineSmall),
              const SizedBox(height: 8),
              Text(subtitle, textAlign: TextAlign.center),
            ],
          ),
        ),
      ),
    ),
  );
}
