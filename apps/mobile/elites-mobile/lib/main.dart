import 'package:flutter/material.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'dart:ui';
import 'app/app.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  FlutterError.onError = (details) {
    try {
      FlutterError.presentError(details);
      if (kDebugMode) debugPrint('ELITES Flutter error: ${details.exceptionAsString()}');
    } catch (_) {}
  };
  PlatformDispatcher.instance.onError = (error, stack) {
    try {
      if (kDebugMode) debugPrint('ELITES async error: $error\n$stack');
    } catch (_) {}
    return true;
  };
  runApp(const ProviderScope(child: ElverseMobileApp()));
}
