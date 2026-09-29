import { View, Text, Pressable } from 'react-native';
import { Calendar, MessageCircle, CheckSquare, ChevronRight, ChevronUp } from 'lucide-react-native';
import { useState } from 'react';
import type { BriefingEvent, BriefingObligation } from '@/lib/homeService';

interface YourDayProps {
  schedule?: BriefingEvent[];
  obligations?: BriefingObligation[];
  importantMessage?: string;
}

function formatEventTime(isoString: string): string {
  try {
    const d = new Date(isoString);
    if (isNaN(d.getTime())) return 'Today';
    return d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  } catch {
    return 'Today';
  }
}

export function YourDay({
  schedule = [],
  obligations = [],
  importantMessage = 'Ahmed sent you an update about the proposal.',
}: YourDayProps) {
  const [expanded, setExpanded] = useState(true);

  const meetingCount = schedule.length;
  const obligationCount = obligations.length;

  return (
    <View className="rounded-2xl border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] bg-white dark:bg-[#0D2924] overflow-hidden mx-4">
      {/* Header */}
      <View className="flex-row justify-between items-center px-4 pt-3">
        <Text className="text-[11px] tracking-[0.2em] text-[#7C8581] font-semibold">YOUR DAY</Text>
        <Pressable className="flex-row items-center">
          <Text className="text-xs text-[#7C8581]">View calendar</Text>
          <ChevronRight size={14} color="#7C8581" />
        </Pressable>
      </View>

      {/* Meetings — collapsible */}
      <Pressable onPress={() => setExpanded(!expanded)} className="flex-row items-center justify-between px-4 pt-4">
        <View className="flex-row items-center gap-3">
          <View className="w-9 h-9 rounded-xl bg-[#176B5B] dark:bg-[#112F29] items-center justify-center">
            <Calendar size={16} color="#FAFAFA" />
          </View>
          <Text className="text-sm font-semibold text-[#161B19] dark:text-[#F7F8F4]">
            {meetingCount} meeting{meetingCount === 1 ? '' : 's'}
          </Text>
        </View>
        {expanded ? <ChevronUp size={16} color="#7C8581" /> : <ChevronRight size={16} color="#7C8581" />}
      </Pressable>

      {expanded && (
        <View className="px-4 pl-16 pb-3">
          {schedule.length > 0 ? (
            schedule.map((event) => (
              <Text key={event.id} className="text-xs text-[#7C8581] mt-1 first:mt-0">
                {formatEventTime(event.start_time)}  •  {event.title}
              </Text>
            ))
          ) : (
            <Text className="text-xs text-[#8E8E93] italic">No meetings scheduled for today</Text>
          )}
        </View>
      )}

      <View className="h-px bg-[#E5EBE7] dark:bg-[rgba(205,237,224,0.10)] mx-4" />

      {/* Important message */}
      <Pressable className="flex-row items-center justify-between px-4 py-3">
        <View className="flex-row items-center gap-3 flex-1">
          <View className="w-9 h-9 rounded-xl bg-[#176B5B] dark:bg-[#112F29] items-center justify-center">
            <MessageCircle size={16} color="#FAFAFA" />
          </View>
          <View className="flex-1">
            <Text className="text-sm font-semibold text-[#161B19] dark:text-[#F7F8F4]">1 important message</Text>
            <Text className="text-xs text-[#7C8581]" numberOfLines={1}>
              {importantMessage}
            </Text>
          </View>
        </View>
        <ChevronRight size={16} color="#7C8581" />
      </Pressable>

      <View className="h-px bg-[#E5EBE7] dark:bg-[rgba(205,237,224,0.10)] mx-4" />

      {/* Obligations / Things to keep in mind */}
      <Pressable className="flex-row justify-between px-4 py-3">
        <View className="flex-row gap-3 flex-1">
          <View className="w-9 h-9 rounded-xl bg-[#176B5B] dark:bg-[#112F29] items-center justify-center">
            <CheckSquare size={16} color="#FAFAFA" />
          </View>
          <View className="flex-1">
            <Text className="text-sm font-semibold text-[#161B19] dark:text-[#F7F8F4]">
              {obligationCount} thing{obligationCount === 1 ? '' : 's'} to keep in mind
            </Text>
            {obligations.length > 0 ? (
              obligations.map((item) => (
                <Text key={item.id} className="text-xs text-[#7C8581] mt-1">
                  • {item.text}
                </Text>
              ))
            ) : (
              <Text className="text-xs text-[#8E8E93] mt-1 italic">All tasks and obligations completed</Text>
            )}
          </View>
        </View>
        <ChevronRight size={16} color="#7C8581" />
      </Pressable>
    </View>
  );
}
