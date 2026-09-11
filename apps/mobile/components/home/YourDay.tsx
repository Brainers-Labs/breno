import { View, Text, Pressable } from 'react-native';
import { Calendar, MessageCircle, CheckSquare, ChevronRight, ChevronUp } from 'lucide-react-native';
import { useState } from 'react';

export function YourDay() {
  const [expanded, setExpanded] = useState(true);
  return (
    <View className="rounded-2xl border border-[#EFEFEF] dark:border-[#1A1A1E] bg-white dark:bg-[#151518] overflow-hidden mx-4">
      {/* Header */}
      <View className="flex-row justify-between items-center px-4 pt-3">
        <Text className="text-[11px] tracking-[0.2em] text-[#6F6F6F] font-semibold">YOUR DAY</Text>
        <Pressable className="flex-row items-center">
          <Text className="text-xs text-[#6F6F6F]">View calendar</Text>
          <ChevronRight size={14} color="#6F6F6F" />
        </Pressable>
      </View>

      {/* 2 meetings — collapsible */}
      <Pressable onPress={() => setExpanded(!expanded)} className="flex-row items-center justify-between px-4 pt-4">
        <View className="flex-row items-center gap-3">
          <View className="w-9 h-9 rounded-xl bg-[#0F0F10] dark:bg-[#2A2A2E] items-center justify-center">
            <Calendar size={16} color="#FAFAFA" />
          </View>
          <Text className="text-sm font-semibold text-[#0F0F10] dark:text-[#FAFAFA]">2 meetings</Text>
        </View>
        {expanded ? <ChevronUp size={16} color="#6F6F6F" /> : <ChevronRight size={16} color="#6F6F6F" />}
      </Pressable>
      {expanded && (
        <View className="px-4 pl-16 pb-3">
          <Text className="text-xs text-[#6F6F6F]">10:00 AM  •  Product Sync</Text>
          <Text className="text-xs text-[#6F6F6F] mt-1">2:00 PM  •  Founders Lab</Text>
        </View>
      )}
      <View className="h-px bg-[#EFEFEF] dark:bg-[#1A1A1E] mx-4" />

      {/* Important message */}
      <Pressable className="flex-row items-center justify-between px-4 py-3">
        <View className="flex-row items-center gap-3 flex-1">
          <View className="w-9 h-9 rounded-xl bg-[#0F0F10] dark:bg-[#2A2A2E] items-center justify-center">
            <MessageCircle size={16} color="#FAFAFA" />
          </View>
          <View className="flex-1">
            <Text className="text-sm font-semibold text-[#0F0F10] dark:text-[#FAFAFA]">1 important message</Text>
            <Text className="text-xs text-[#6F6F6F]" numberOfLines={1}>
              Ahmed sent you an update about the proposal.
            </Text>
          </View>
        </View>
        <ChevronRight size={16} color="#6F6F6F" />
      </Pressable>
      <View className="h-px bg-[#EFEFEF] dark:bg-[#1A1A1E] mx-4" />

      {/* Keep in mind */}
      <Pressable className="flex-row justify-between px-4 py-3">
        <View className="flex-row gap-3 flex-1">
          <View className="w-9 h-9 rounded-xl bg-[#0F0F10] dark:bg-[#2A2A2E] items-center justify-center">
            <CheckSquare size={16} color="#FAFAFA" />
          </View>
          <View className="flex-1">
            <Text className="text-sm font-semibold text-[#0F0F10] dark:text-[#FAFAFA]">3 things to keep in mind</Text>
            <Text className="text-xs text-[#6F6F6F]">• Follow up on the proposal</Text>
            <Text className="text-xs text-[#6F6F6F]">• Review the product feedback</Text>
            <Text className="text-xs text-[#6F6F6F]">• Prepare for tomorrow’s meeting</Text>
          </View>
        </View>
        <ChevronRight size={16} color="#6F6F6F" />
      </Pressable>
    </View>
  );
}
