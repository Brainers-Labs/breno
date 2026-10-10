import React, { useEffect, useRef } from 'react';
import { View, Animated, StyleSheet, Dimensions } from 'react-native';
import { LinearGradient } from 'expo-linear-gradient';

const { width, height } = Dimensions.get('window');

export type VoiceState = 'idle' | 'listening' | 'speaking';

interface AnimatedGradientBGProps {
  state?: VoiceState;
}

/**
 * AnimatedGradientBG — Gemini-style full-screen animated gradient.
 *
 * Idle/Listening: soft white → periwinkle blue pooling at the bottom.
 * Speaking: warm lime-green + cream-yellow blobs from top corners, breathing.
 *
 * We crossfade between layered LinearGradients using Animated opacity so
 * that we can achieve smooth color transitions (LinearGradient colors[]
 * cannot be animated directly with the Animated API).
 */
export function AnimatedGradientBG({ state = 'idle' }: AnimatedGradientBGProps) {
  // Animated values for each gradient layer
  const idleOpacity = useRef(new Animated.Value(1)).current;
  const speakingOpacity = useRef(new Animated.Value(0)).current;

  // "Breathing" scale for the speaking blobs
  const breatheAnim = useRef(new Animated.Value(1)).current;

  // Pulse animation for the idle blue pool
  const idlePulse = useRef(new Animated.Value(0.85)).current;

  useEffect(() => {
    if (state === 'speaking') {
      // Crossfade to speaking gradient
      Animated.parallel([
        Animated.timing(idleOpacity, { toValue: 0, duration: 800, useNativeDriver: true }),
        Animated.timing(speakingOpacity, { toValue: 1, duration: 800, useNativeDriver: true }),
      ]).start();

      // Breathe loop for speaking blobs
      Animated.loop(
        Animated.sequence([
          Animated.timing(breatheAnim, { toValue: 1.12, duration: 3000, useNativeDriver: true }),
          Animated.timing(breatheAnim, { toValue: 0.92, duration: 3000, useNativeDriver: true }),
        ])
      ).start();
    } else {
      // Crossfade back to idle
      Animated.parallel([
        Animated.timing(idleOpacity, { toValue: 1, duration: 800, useNativeDriver: true }),
        Animated.timing(speakingOpacity, { toValue: 0, duration: 800, useNativeDriver: true }),
      ]).start();
      breatheAnim.stopAnimation();
      breatheAnim.setValue(1);
    }
  }, [state]);

  // Idle blue pool pulsing (always running)
  useEffect(() => {
    Animated.loop(
      Animated.sequence([
        Animated.timing(idlePulse, { toValue: 1, duration: 4000, useNativeDriver: true }),
        Animated.timing(idlePulse, { toValue: 0.78, duration: 4000, useNativeDriver: true }),
      ])
    ).start();
  }, []);

  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="none">
      {/* ── Base ivory background ── */}
      <View style={[StyleSheet.absoluteFill, { backgroundColor: '#F7F8F4' }]} />

      {/* ── IDLE / LISTENING LAYER: ivory → emerald/mint ambient glow at bottom ── */}
      <Animated.View style={[StyleSheet.absoluteFill, { opacity: idleOpacity }]}>
        {/* Subtle accent tint pool at bottom */}
        <Animated.View
          style={[
            styles.bluePool,
            { opacity: idlePulse },
          ]}
        >
          <LinearGradient
            colors={['transparent', 'rgba(23, 107, 91, 0.04)', 'rgba(143, 216, 191, 0.08)']}
            locations={[0, 0.5, 1]}
            style={StyleSheet.absoluteFill}
          />
        </Animated.View>

        {/* Subtle top-left mint glow */}
        <LinearGradient
          colors={['rgba(143, 216, 191, 0.06)', 'transparent']}
          start={{ x: 0, y: 0 }}
          end={{ x: 0.5, y: 0.5 }}
          style={styles.topLeftGlow}
        />
      </Animated.View>

      {/* ── SPEAKING LAYER: emerald + mint intelligence blobs ── */}
      <Animated.View style={[StyleSheet.absoluteFill, { opacity: speakingOpacity }]}>
        {/* Top-left emerald blob */}
        <Animated.View
          style={[
            styles.speakBlobTopLeft,
            { transform: [{ scale: breatheAnim }] },
          ]}
        >
          <LinearGradient
            colors={['rgba(23, 107, 91, 0.25)', 'transparent']}
            start={{ x: 0, y: 0 }}
            end={{ x: 1, y: 1 }}
            style={StyleSheet.absoluteFill}
          />
        </Animated.View>

        {/* Top-right mint blob */}
        <Animated.View
          style={[
            styles.speakBlobTopRight,
            {
              transform: [
                {
                  scale: breatheAnim.interpolate({
                    inputRange: [0.92, 1.12],
                    outputRange: [1.1, 0.88],
                  }),
                },
              ],
            },
          ]}
        >
          <LinearGradient
            colors={['rgba(143, 216, 191, 0.30)', 'transparent']}
            start={{ x: 1, y: 0 }}
            end={{ x: 0, y: 1 }}
            style={StyleSheet.absoluteFill}
          />
        </Animated.View>

        {/* Overlay fade to ivory at bottom */}
        <LinearGradient
          colors={['transparent', 'rgba(247, 248, 244, 0.7)']}
          locations={[0.5, 1]}
          style={StyleSheet.absoluteFill}
        />
      </Animated.View>
    </View>
  );
}

const styles = StyleSheet.create({
  bluePool: {
    position: 'absolute',
    bottom: 0,
    left: 0,
    right: 0,
    height: height * 0.55,
  },
  topLeftGlow: {
    position: 'absolute',
    top: 0,
    left: 0,
    width: width * 0.6,
    height: height * 0.25,
  },
  speakBlobTopLeft: {
    position: 'absolute',
    top: -height * 0.1,
    left: -width * 0.15,
    width: width * 0.85,
    height: height * 0.55,
    borderRadius: width,
  },
  speakBlobTopRight: {
    position: 'absolute',
    top: -height * 0.08,
    right: -width * 0.15,
    width: width * 0.75,
    height: height * 0.5,
    borderRadius: width,
  },
});
