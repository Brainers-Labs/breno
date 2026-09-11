import { View, Text, ScrollView } from 'react-native';
import { LinearGradient } from 'expo-linear-gradient';
import { MobileTopBar } from '@/components/navigation/MobileTopBar';
import { YourDay } from '@/components/home/YourDay';
import { BrenoNoticed } from '@/components/home/BrenoNoticed';
import { AskBreno } from '@/components/home/AskBreno';
import { useState } from 'react';

export default function Home() {
  const [greeting] = useState(() => {
    const h = new Date().getHours();
    if (h < 12) return 'Good morning';
    if (h < 18) return 'Good afternoon';
    return 'Good evening';
  });

  return (
    <View style={{ flex: 1, backgroundColor: '#FAFAFA' }} className="bg-[#FAFAFA] dark:bg-[#0F0F10]">
      {/* Top gradient glow */}
      <LinearGradient
        colors={['transparent', 'rgba(99,102,241,0.08)']}
        style={{ position: 'absolute', top: 0, right: 0, width: 220, height: 220, borderRadius: 110 }}
      />

      {/* PWA-style Top Bar */}
      <MobileTopBar />

      <ScrollView
        contentContainerStyle={{ paddingTop: 16, paddingBottom: 120, gap: 0 }}
        showsVerticalScrollIndicator={false}
        style={{ flex: 1 }}
      >
        {/* Greeting */}
        <View className="px-4 mb-6">
          <Text className="text-[22px] font-bold text-[#0F0F10] dark:text-[#FAFAFA]" style={{ fontFamily: 'Satoshi-Bold' }}>
            {greeting}, Ismail.
          </Text>
          <Text className="text-sm text-[#6F6F6F] mt-1 font-medium">Here’s what matters today.</Text>
        </View>

        {/* YOUR DAY */}
        <YourDay />

        {/* BRENO NOTICED */}
        <BrenoNoticed onRemind={() => {}} />

        {/* ASK BRENO */}
        <AskBreno onAsk={() => {}} onMic={() => {}} />
      </ScrollView>
    </View>
  );
}
