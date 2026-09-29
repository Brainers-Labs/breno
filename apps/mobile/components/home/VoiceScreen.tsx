import React, { useState, useEffect, useRef } from 'react';
import {
  View,
  Text,
  Pressable,
  Modal,
  StyleSheet,
  Animated,
  Dimensions,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  Mic,
  X,
} from 'lucide-react-native';
import Svg, { Path, Circle } from 'react-native-svg';
import { AnimatedGradientBG } from './AnimatedGradientBG';
import { VoiceOrb } from './VoiceOrb';
import type { VoiceState } from './AnimatedGradientBG';

function CameraIcon({ size = 20, color = '#1E293B' }: { size?: number; color?: string }) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
      <Path d="M14.5 4h-5L7 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-3l-2.5-3z" />
      <Circle cx="12" cy="13" r="3" />
    </Svg>
  );
}

function UploadIcon({ size = 20, color = '#1E293B' }: { size?: number; color?: string }) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
      <Path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
      <Path d="m17 8-5-5-5 5" />
      <Path d="M12 3v12" />
    </Svg>
  );
}

interface VoiceScreenProps {
  visible: boolean;
  onClose: () => void;
}

const { height } = Dimensions.get('window');

/**
 * VoiceScreen — Full-screen voice overlay matching the Gemini iOS app.
 *
 * Layout (top → bottom):
 *   ┌─────────────────────────┐
 *   │  [≡]              [···] │  ← minimal top bar
 *   │                         │
 *   │  Response text here...  │  ← AI response (appears once speaking)
 *   │                         │
 *   │    Tap to interrupt     │  ← hint shown when AI is speaking
 *   │                         │
 *   │  [prev] [up] [orb] [mic] [X]  │  ← voice toolbar strip
 *   └─────────────────────────┘
 *
 * State machine: idle → listening → speaking → idle
 * (In real integration, wired to the voice SDK. Here we demo the transition
 * automatically so the UI can be tested without a live mic.)
 */
export function VoiceScreen({ visible, onClose }: VoiceScreenProps) {
  const insets = useSafeAreaInsets();
  const [voiceState, setVoiceState] = useState<VoiceState>('idle');
  const [responseText, setResponseText] = useState('');
  const textOpacity = useRef(new Animated.Value(0)).current;
  const hintOpacity = useRef(new Animated.Value(0)).current;
  const interruptOpacity = useRef(new Animated.Value(0)).current;

  // Demo: auto-cycle states when opened
  useEffect(() => {
    if (!visible) {
      setVoiceState('idle');
      setResponseText('');
      textOpacity.setValue(0);
      hintOpacity.setValue(0);
      interruptOpacity.setValue(0);
      return;
    }

    // Start listening immediately when opened
    setVoiceState('listening');

    // After 1.5s show "Tap to interrupt" hint while listening
    const t1 = setTimeout(() => {
      Animated.timing(hintOpacity, { toValue: 1, duration: 400, useNativeDriver: true }).start();
    }, 1500);

    // After 2.5s switch to speaking and show response
    const t2 = setTimeout(() => {
      setVoiceState('speaking');
      hintOpacity.setValue(0);

      // Show response text
      setResponseText("Hello! I'm listening. How can I help you today?");
      Animated.timing(textOpacity, { toValue: 1, duration: 500, useNativeDriver: true }).start();

      // Show "Tap to interrupt" below the response text
      setTimeout(() => {
        Animated.timing(interruptOpacity, { toValue: 1, duration: 300, useNativeDriver: true }).start();
      }, 600);
    }, 2500);

    return () => {
      clearTimeout(t1);
      clearTimeout(t2);
    };
  }, [visible]);

  const handleInterrupt = () => {
    setVoiceState('listening');
    setResponseText('');
    textOpacity.setValue(0);
    interruptOpacity.setValue(0);
    Animated.timing(hintOpacity, { toValue: 1, duration: 300, useNativeDriver: true }).start();
  };

  const handleClose = () => {
    setVoiceState('idle');
    onClose();
  };

  return (
    <Modal
      visible={visible}
      animationType="fade"
      transparent={false}
      statusBarTranslucent
      onRequestClose={handleClose}
    >
      <View style={styles.root}>
        {/* Full-screen animated gradient background */}
        <AnimatedGradientBG state={voiceState} />

        {/* ── Top bar ── */}
        <View style={[styles.topBar, { paddingTop: insets.top + 12 }]}>
          <Pressable style={styles.iconBtn} onPress={handleClose}>
            <View style={styles.hamburgerLine} />
            <View style={[styles.hamburgerLine, { width: 14 }]} />
            <View style={styles.hamburgerLine} />
          </Pressable>
          <View style={{ flex: 1 }} />
          <Pressable style={styles.iconBtn}>
            <View style={styles.dotsRow}>
              {[0, 1, 2].map((i) => (
                <View key={i} style={styles.dot} />
              ))}
            </View>
          </Pressable>
        </View>

        {/* ── Response text area ── */}
        <View style={styles.contentArea}>
          {responseText ? (
            <Animated.Text style={[styles.responseText, { opacity: textOpacity }]}>
              {responseText}
            </Animated.Text>
          ) : (
            <Animated.Text style={[styles.listeningHint, { opacity: hintOpacity }]}>
              Listening…
            </Animated.Text>
          )}

          {/* "Tap to interrupt" */}
          {voiceState === 'speaking' && (
            <Pressable onPress={handleInterrupt}>
              <Animated.Text style={[styles.interruptLabel, { opacity: interruptOpacity }]}>
                Tap to interrupt
              </Animated.Text>
            </Pressable>
          )}
        </View>

        {/* ── Voice toolbar strip matching sample video ── */}
        <View
          style={[
            styles.toolbar,
            { paddingBottom: Math.max(insets.bottom + 16, 28) },
          ]}
        >
          {/* Left utility buttons */}
          <Pressable style={styles.toolbarBtn} accessibilityLabel="Camera">
            <CameraIcon size={20} color="#161B19" />
          </Pressable>
          <Pressable style={styles.toolbarBtn} accessibilityLabel="Upload">
            <UploadIcon size={20} color="#161B19" />
          </Pressable>

          {/* Voice Orb with Ocean Wave (center) */}
          <Pressable onPress={handleInterrupt} style={styles.orbWrapper} accessibilityLabel="Audio button">
            <VoiceOrb state={voiceState} />
          </Pressable>

          {/* Right utility buttons */}
          <Pressable
            style={styles.toolbarBtn}
            onPress={() => setVoiceState(voiceState === 'listening' ? 'idle' : 'listening')}
            accessibilityLabel="Mute toggle"
          >
            <Mic size={20} color="#161B19" strokeWidth={1.8} />
          </Pressable>
          <Pressable style={styles.toolbarBtn} onPress={handleClose} accessibilityLabel="Close voice mode">
            <X size={20} color="#161B19" strokeWidth={1.8} />
          </Pressable>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
    backgroundColor: '#F7F8F4',
  },
  topBar: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 20,
    paddingBottom: 8,
  },
  iconBtn: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
  },
  hamburgerLine: {
    width: 18,
    height: 1.5,
    backgroundColor: '#7C8581',
    borderRadius: 1,
    marginVertical: 2,
  },
  dotsRow: {
    flexDirection: 'row',
    gap: 3,
  },
  dot: {
    width: 4,
    height: 4,
    borderRadius: 2,
    backgroundColor: '#7C8581',
  },
  contentArea: {
    flex: 1,
    paddingHorizontal: 24,
    paddingTop: 24,
  },
  responseText: {
    fontSize: 22,
    fontWeight: '500',
    color: '#161B19',
    lineHeight: 32,
    letterSpacing: -0.3,
  },
  listeningHint: {
    fontSize: 16,
    color: '#7C8581',
    fontStyle: 'italic',
  },
  interruptLabel: {
    marginTop: 20,
    fontSize: 14,
    color: '#7C8581',
    alignSelf: 'center',
    backgroundColor: 'rgba(255,255,255,0.85)',
    borderWidth: 1,
    borderColor: '#E5EBE7',
    borderRadius: 20,
    paddingVertical: 8,
    paddingHorizontal: 20,
    overflow: 'hidden',
  },
  toolbar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 20,
    gap: 6,
  },
  toolbarBtn: {
    width: 48,
    height: 48,
    borderRadius: 24,
    backgroundColor: '#E8EFEB',
    borderWidth: 1,
    borderColor: '#E5EBE7',
    alignItems: 'center',
    justifyContent: 'center',
  },
  orbWrapper: {
    marginHorizontal: 4,
  },
});
