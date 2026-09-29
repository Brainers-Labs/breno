import React from 'react';
import { View, Text, Pressable, StyleSheet, useColorScheme } from 'react-native';
import { Mic, Plus } from 'lucide-react-native';

interface AskBrenoProps {
  onAsk?: () => void;
  onMic?: () => void;
}

/**
 * AskBreno — Single floating chat input strip matching the Gemini reference.
 *
 * Features:
 *  - Single unified input bar (upper bar removed per user request)
 *  - Crisp subtle border
 *  - "+", "Ask Breno", mic trigger, and audio waveform button
 *  - Uses system accent color (#176B5B)
 */
export function AskBreno({ onAsk, onMic }: AskBrenoProps) {
  const scheme = useColorScheme();
  const isDark = scheme === 'dark';

  return (
    <View style={styles.wrapper}>
      {/* ── Single Gemini-style input strip with subtle border ── */}
      <View
        style={[
          styles.bottomStrip,
          {
            backgroundColor: isDark ? '#0D2924' : '#FFFFFF',
            borderColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E5EBE7',
            shadowOpacity: isDark ? 0.25 : 0.06,
          },
        ]}
      >
        {/* Plus (+) action */}
        <Pressable
          style={({ pressed }) => [styles.plusBtn, pressed && { opacity: 0.6 }]}
          onPress={onAsk}
          accessibilityLabel="Add attachment"
        >
          <Plus size={20} color={isDark ? '#CDEDE0' : '#7C8581'} strokeWidth={2} />
        </Pressable>

        {/* Text placeholder with cursor */}
        <Pressable
          style={styles.ghostInput}
          onPress={onAsk}
          accessibilityLabel="Ask Breno"
        >
          <View style={styles.inputInner}>
            <View style={[styles.cursor, { backgroundColor: '#176B5B' }]} />
            <Text
              style={[
                styles.ghostInputText,
                { color: isDark ? '#9BA8A3' : '#7C8581' },
              ]}
            >
              Ask Breno
            </Text>
          </View>
        </Pressable>

        {/* Mic icon button */}
        <Pressable
          style={({ pressed }) => [styles.stripIconBtn, pressed && { opacity: 0.7 }]}
          onPress={onMic}
          accessibilityLabel="Voice input"
        >
          <Mic size={20} color={isDark ? '#CDEDE0' : '#161B19'} strokeWidth={1.9} />
        </Pressable>

        {/* Audio waveform button (opens voice mode) */}
        <Pressable
          style={({ pressed }) => [
            styles.waveformBtn,
            {
              backgroundColor: isDark ? 'rgba(23, 107, 91, 0.25)' : '#CDEDE0',
              opacity: pressed ? 0.8 : 1,
            },
          ]}
          onPress={onMic}
          accessibilityLabel="Start voice search"
        >
          <View style={styles.waveformContainer}>
            <View style={[styles.waveBar, { height: 8, backgroundColor: isDark ? '#8FD8BF' : '#176B5B' }]} />
            <View style={[styles.waveBar, { height: 16, backgroundColor: isDark ? '#8FD8BF' : '#176B5B' }]} />
            <View style={[styles.waveBar, { height: 6, backgroundColor: isDark ? '#8FD8BF' : '#176B5B' }]} />
          </View>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  wrapper: {
    marginHorizontal: 16,
    marginTop: 18,
  },
  bottomStrip: {
    flexDirection: 'row',
    alignItems: 'center',
    borderRadius: 30,
    height: 56,
    paddingHorizontal: 12,
    gap: 8,
    borderWidth: 1,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 3 },
    shadowRadius: 10,
    elevation: 4,
  },
  plusBtn: {
    width: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
  },
  ghostInput: {
    flex: 1,
    height: 40,
    justifyContent: 'center',
  },
  inputInner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 2,
  },
  cursor: {
    width: 2,
    height: 18,
    borderRadius: 1,
    marginRight: 2,
  },
  ghostInputText: {
    fontSize: 16,
    fontFamily: 'Satoshi-Regular',
    letterSpacing: -0.2,
  },
  stripIconBtn: {
    width: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
  },
  waveformBtn: {
    width: 38,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
  },
  waveformContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 3,
    height: 18,
    justifyContent: 'center',
  },
  waveBar: {
    width: 2.5,
    borderRadius: 2,
  },
});
