import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

const mobileBrand = 'ELITES';
const mobileTabNames = ["Home", "Courses", "Mentors", "Sessions", "Profile"];
const mobileTabIcons = [Icons.school_outlined,Icons.menu_book_outlined,Icons.people_outline,Icons.calendar_month_outlined,Icons.person_outline];

final appRouter = GoRouter(initialLocation: '/', routes: [
  GoRoute(path: '/', builder: (context, state) => const MobileHomeScreen()),
  GoRoute(path: '/onboarding', builder: (context, state) => const LaunchRouteScreen(title: 'ELITES Onboarding', subtitle: 'Choose a learning path and set your first goal.')),
  GoRoute(path: '/login', builder: (context, state) => const LaunchRouteScreen(title: 'Sign in', subtitle: 'Email and secure password authentication.')),
  GoRoute(path: '/register', builder: (context, state) => const LaunchRouteScreen(title: 'Create learner account', subtitle: 'Register and verify your ELITES email.')),
  GoRoute(path: '/verify', builder: (context, state) => const LaunchRouteScreen(title: 'Verify email', subtitle: 'Open the secure confirmation link sent to your inbox.')),
  GoRoute(path: '/home', builder: (context, state) => const LaunchRouteScreen(title: 'Home', subtitle: 'Rank banner, streak, continue learning, and recommendations.')),
  GoRoute(path: '/courses', builder: (context, state) => const LaunchRouteScreen(title: 'Course catalog', subtitle: 'Browse published courses by stack and rank.')),
  GoRoute(path: '/courses/:id', builder: (context, state) => LaunchRouteScreen(title: 'Course ${state.pathParameters['id']}', subtitle: 'Syllabus, prerequisites, tutor, reviews, and enroll.')),
  GoRoute(path: '/courses/:id/player', builder: (context, state) => LaunchRouteScreen(title: 'Course player', subtitle: 'Video, transcript, notes, quiz, and discussion.')),
  GoRoute(path: '/mentor-ai', builder: (context, state) => const LaunchRouteScreen(title: 'Mentor AI', subtitle: 'Real-time guidance with tool approval and rank-aware answers.')),
  GoRoute(path: '/mentors', builder: (context, state) => const LaunchRouteScreen(title: 'Mentors', subtitle: 'Mentors available to learners at Rank B and above.')),
  GoRoute(path: '/mentors/:id', builder: (context, state) => LaunchRouteScreen(title: 'Mentor ${state.pathParameters['id']}', subtitle: 'Profile, availability, session types, and reviews.')),
  GoRoute(path: '/mentors/:id/book', builder: (context, state) => LaunchRouteScreen(title: 'Book session', subtitle: 'Choose an available slot and pay securely with Paystack.')),
  GoRoute(path: '/sessions', builder: (context, state) => const LaunchRouteScreen(title: 'Sessions', subtitle: 'Upcoming and completed mentor sessions.')),
  GoRoute(path: '/sessions/:id', builder: (context, state) => LaunchRouteScreen(title: 'Session ${state.pathParameters['id']}', subtitle: 'Join, chat, meeting notes, and feedback.')),
  GoRoute(path: '/progress', builder: (context, state) => const LaunchRouteScreen(title: 'Progress', subtitle: 'Ranks, stacks, timeline, and achievements.')),
  GoRoute(path: '/certificates', builder: (context, state) => const LaunchRouteScreen(title: 'Certificates', subtitle: 'Issued credentials with QR verification.')),
  GoRoute(path: '/profile', builder: (context, state) => const LaunchRouteScreen(title: 'Profile', subtitle: 'Bio, ranks, and account details.')),
  GoRoute(path: '/notifications', builder: (context, state) => const LaunchRouteScreen(title: 'Notifications', subtitle: 'Realtime personal and session notifications.')),
  GoRoute(path: '/settings', builder: (context, state) => const LaunchRouteScreen(title: 'Settings', subtitle: 'Security, privacy, notifications, and offline media.')),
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
              Icon(Icons.school_outlined, size: 48, color: Theme.of(context).colorScheme.primary),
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
