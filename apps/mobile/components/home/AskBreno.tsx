import { View, Text, Pressable } from 'react-native';
import { LinearGradient } from 'expo-linear-gradient';
import { Mic, AudioLines } from 'lucide-react-native';

export function AskBreno({ onAsk, onMic }: { onAsk?: () => void; onMic?: () => void }) {
  return (
    <View className="mx-4 mt-4">
      <LinearGradient
        colors={['#8A5CF6', '#6366F1', '#3D9BFF']}
        start={{ x: 0, y: 0 }}
        end={{ x: 1, y: 1 }}
        style={{ borderRadius: 28, padding: 1 }}
      >
        <Pressable
          onPress={onAsk}
          className="flex-row items-center justify-between bg-[#FAFAFA] dark:bg-[#0F0F10] rounded-[27px] px-4 py-3"
        >
          <View className="flex-row items-center gap-3 flex-1">
            <View className="w-9 h-9 rounded-full bg-[#0F0F10] dark:bg-[#FAFAFA] items-center justify-center">
              <AudioLines size={16} color="#FAFAFA" />
            </View>
            <View className="flex-1">
              <Text className="text-sm font-semibold text-[#0F0F10] dark:text-[#FAFAFA]" style={{ fontFamily: 'Satoshi-Bold' }}>
                Ask Breno anything
              </Text>
              <Text className="text-xs text-[#6F6F6F]">“What should I focus on today?”</Text>
            </View>
          </View>
          <Pressable
            onPress={onMic}
            className="w-10 h-10 rounded-full bg-white dark:bg-[#FAFAFA] items-center justify-center shadow"
          >
            <Mic size={18} color="#0F0F10" />
          </Pressable>
        </Pressable>
      </LinearGradient>
      <View className="items-center mt-3">
        <View className="flex-row items-center gap-2 border border-[#EFEFEF] dark:border-[#1A1A1E] rounded-full px-3 py-1.5 bg-white dark:bg-[#151518]">
          <AudioLines size={12} color="#6F6F6F" />
          <Text className="text-xs text-[#6F6F6F]">Talk to Breno</Text>
        </View>
      </View>
    </View>
  );
}
