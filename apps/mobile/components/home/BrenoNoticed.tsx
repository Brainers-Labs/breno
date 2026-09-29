import { View, Text, Pressable } from 'react-native';
import { Lightbulb, CalendarDays } from 'lucide-react-native';

interface BrenoNoticedProps {
  noticeText?: string;
  promptText?: string;
  actionLabel?: string;
  onRemind?: () => void;
}

export function BrenoNoticed({
  noticeText = 'You mentioned following up with Ahmed tomorrow.',
  promptText = 'Would you like me to set a reminder for you?',
  actionLabel = 'Remind me\ntomorrow',
  onRemind,
}: BrenoNoticedProps) {
  return (
    <View className="rounded-2xl border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] bg-white dark:bg-[#0D2924] p-4 mx-4 mt-4 flex-row gap-3">
      <View className="w-9 h-9 rounded-xl bg-[#176B5B] dark:bg-[#112F29] items-center justify-center shrink-0">
        <Lightbulb size={16} color="#8FD8BF" />
      </View>
      <View className="flex-1">
        <Text className="text-[11px] tracking-[0.2em] text-[#7C8581] font-semibold mb-1">BRENO NOTICED</Text>
        <Text className="text-sm font-semibold text-[#161B19] dark:text-[#F7F8F4] leading-5">
          {noticeText}
        </Text>
        <Text className="text-xs text-[#7C8581] mt-1">{promptText}</Text>
      </View>
      <Pressable
        onPress={onRemind}
        className="self-center flex-row items-center gap-2 bg-[#176B5B] rounded-xl px-3 py-2 shrink-0"
      >
        <CalendarDays size={14} color="#8FD8BF" />
        <Text className="text-xs font-semibold text-white text-center">
          {actionLabel}
        </Text>
      </Pressable>
    </View>
  );
}
