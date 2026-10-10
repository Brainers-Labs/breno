import React, { useEffect, useRef } from 'react';
import { View, Animated, StyleSheet, Easing } from 'react-native';
import Svg, { Path, Defs, LinearGradient as SvgGradient, Stop, Rect } from 'react-native-svg';
import type { VoiceState } from './AnimatedGradientBG';

interface VoiceOrbProps {
  state?: VoiceState;
}

const ORB_W = 126;
const ORB_H = 54;
const ORB_R = 27;

/**
 * VoiceOrb — Fluid ocean wave animation inside the audio pill button.
 *
 * Faithfully matches the sample video (seconds 13–28):
 * - Clean, stable white capsule button (no outer distortion/squish, no boxy halos)
 * - Lower interior is a living body of water with multi-layered ocean waves
 * - Front and back fluid wave layers oscillate continuously with harmonic phase shifts
 * - In 'speaking' mode: wave height swells and ripples with voice resonance
 * - In 'listening' mode: smooth, gentle ocean tide undulation
 */
export function VoiceOrb({ state = 'idle' }: VoiceOrbProps) {
  // Wave phase translation drivers (continuous 60fps loop)
  const wave1Phase = useRef(new Animated.Value(0)).current;
  const wave2Phase = useRef(new Animated.Value(0)).current;

  // Wave amplitude/level swell based on voice state
  const swellAnim = useRef(new Animated.Value(0)).current;

  useEffect(() => {
    // Continuous ocean wave 1 translation
    const loop1 = Animated.loop(
      Animated.timing(wave1Phase, {
        toValue: 1,
        duration: state === 'speaking' ? 1800 : 2800,
        easing: Easing.linear,
        useNativeDriver: true,
      })
    );

    // Continuous ocean wave 2 translation (opposing / offset phase)
    const loop2 = Animated.loop(
      Animated.timing(wave2Phase, {
        toValue: 1,
        duration: state === 'speaking' ? 2400 : 3800,
        easing: Easing.linear,
        useNativeDriver: true,
      })
    );

    loop1.start();
    loop2.start();

    // Swell transition based on state
    if (state === 'speaking') {
      Animated.spring(swellAnim, {
        toValue: 1,
        friction: 6,
        tension: 40,
        useNativeDriver: true,
      }).start();
    } else if (state === 'listening') {
      Animated.spring(swellAnim, {
        toValue: 0.5,
        friction: 7,
        tension: 40,
        useNativeDriver: true,
      }).start();
    } else {
      Animated.timing(swellAnim, {
        toValue: 0,
        duration: 400,
        useNativeDriver: true,
      }).start();
    }

    return () => {
      loop1.stop();
      loop2.stop();
    };
  }, [state]);

  // Translate a 2x-wide wave horizontally: 0 to -ORB_W
  const translateX1 = wave1Phase.interpolate({
    inputRange: [0, 1],
    outputRange: [0, -ORB_W],
  });

  const translateX2 = wave2Phase.interpolate({
    inputRange: [0, 1],
    outputRange: [-ORB_W, 0],
  });

  // Vertical swell of the fluid level
  const translateY = swellAnim.interpolate({
    inputRange: [0, 0.5, 1],
    outputRange: [4, 0, -4],
  });

  // Wave path generators for a 2x wide canvas (252px total width, 40px height)
  // Two full sine cycles so seamless looping is mathematically perfect
  const wavePathBack = `
    M 0 16
    Q 31.5 8, 63 16
    T 126 16
    T 189 16
    T 252 16
    L 252 50
    L 0 50
    Z
  `;

  const wavePathFront = `
    M 0 18
    Q 31.5 24, 63 18
    T 126 18
    T 189 18
    T 252 18
    L 252 50
    L 0 50
    Z
  `;

  return (
    <View style={styles.pillContainer}>
      {/* Outer stable white capsule shell */}
      <View style={styles.pillShell}>
        {/* Ocean fluid reservoir */}
        <Animated.View
          style={[
            styles.fluidContainer,
            {
              transform: [{ translateY }],
            },
          ]}
        >
          {/* Back Wave (Deep Azure & Sapphire) */}
          <Animated.View
            style={[
              styles.waveLayer,
              {
                transform: [{ translateX: translateX1 }],
                opacity: 0.65,
              },
            ]}
          >
            <Svg width={ORB_W * 2} height={46} viewBox={`0 0 ${ORB_W * 2} 46`}>
              <Defs>
                <SvgGradient id="deepOcean" x1="0" y1="0" x2="0" y2="1">
                  <Stop offset="0%" stopColor="#176B5B" stopOpacity="0.85" />
                  <Stop offset="50%" stopColor="#0D2924" stopOpacity="0.95" />
                  <Stop offset="100%" stopColor="#071412" stopOpacity="1" />
                </SvgGradient>
              </Defs>
              <Path d={wavePathBack} fill="url(#deepOcean)" />
            </Svg>
          </Animated.View>

          {/* Front Wave (Luminous Emerald-Mint Intelligence with bright crest) */}
          <Animated.View
            style={[
              styles.waveLayer,
              {
                transform: [{ translateX: translateX2 }],
                opacity: 0.95,
              },
            ]}
          >
            <Svg width={ORB_W * 2} height={46} viewBox={`0 0 ${ORB_W * 2} 46`}>
              <Defs>
                <SvgGradient id="oceanSurface" x1="0" y1="0" x2="0" y2="1">
                  <Stop offset="0%" stopColor="#8FD8BF" stopOpacity="0.95" />
                  <Stop offset="35%" stopColor="#176B5B" stopOpacity="0.95" />
                  <Stop offset="100%" stopColor="#0D2924" stopOpacity="1" />
                </SvgGradient>
              </Defs>
              <Path d={wavePathFront} fill="url(#oceanSurface)" />
            </Svg>
          </Animated.View>
        </Animated.View>

        {/* Top soft white vignette blend */}
        <View pointerEvents="none" style={styles.frostedTopOverlay} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  pillContainer: {
    width: ORB_W,
    height: ORB_H,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pillShell: {
    width: ORB_W,
    height: ORB_H,
    borderRadius: ORB_R,
    backgroundColor: '#FFFFFF',
    overflow: 'hidden',
    borderWidth: 1,
    borderColor: 'rgba(23, 107, 91, 0.18)',
    shadowColor: '#071412',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.12,
    shadowRadius: 10,
    elevation: 6,
    position: 'relative',
  },
  fluidContainer: {
    position: 'absolute',
    bottom: -2,
    left: 0,
    right: 0,
    height: 38,
  },
  waveLayer: {
    position: 'absolute',
    bottom: 0,
    left: 0,
    width: ORB_W * 2,
    height: 46,
  },
  frostedTopOverlay: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    height: 20,
    backgroundColor: 'rgba(255, 255, 255, 0.4)',
  },
});
