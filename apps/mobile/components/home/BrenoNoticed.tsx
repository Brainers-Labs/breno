import { View, Text, Pressable } from 'react-native';
import { Lightbulb, CalendarDays } from 'lucide-react-native';

export function BrenoNoticed({ onRemind }: { onRemind?: () => void }) {
  return (
    <View className="rounded-2xl border border-[#EFEFEF] dark:border-[#1A1A1E] bg-white dark:bg-[#151518] p-4 mx-4 mt-4 flex-row gap-3">
      <View className="w-9 h-9 rounded-xl bg-[#0F0F10] dark:bg-[#2A2A2E] items-center justify-center shrink-0">
        <Lightbulb size={16} color="#FAFAFA" />
      </View>
      <View className="flex-1">
        <Text className="text-[11px] tracking-[0.2em] text-[#6F6F6F] font-semibold mb-1">BRENO NOTICED</Text>
        <Text className="text-sm font-semibold text-[#0F0F10] dark:text-[#FAFAFA] leading-5">
          You mentioned following up with Ahmed tomorrow.
        </Text>
        <Text className="text-xs text-[#6F6F6F] mt-1">Would you like me to set a reminder for you?</Text>
      </View>
      <Pressable
        onPress={onRemind}
        className="self-center flex-row items-center gap-2 bg-[#0F0F10] dark:bg-[#FAFAFA] rounded-xl px-3 py-2 shrink-0"
      >
        <CalendarDays size={14} color={onRemind ? '#FAFAFA' : '#FAFAFA'} />
        <Text className="text-xs font-semibold text-[#FAFAFA] dark:text-[#0F0F10]">Remind me{"\n"}tomorrow</Text>
      </Pressable>
    </View>
  );
}
