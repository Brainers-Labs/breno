import { View, Text, ScrollView, RefreshControl } from 'react-native';
import { MobileTopBar } from '@/components/navigation/MobileTopBar';
import { YourDay } from '@/components/home/YourDay';
import { BrenoNoticed } from '@/components/home/BrenoNoticed';
import { AskBreno } from '@/components/home/AskBreno';
import { AnimatedGradientBG } from '@/components/home/AnimatedGradientBG';
import { VoiceScreen } from '@/components/home/VoiceScreen';
import { useState, useEffect, useCallback } from 'react';
import {
  fetchUserProfile,
  fetchDailyBriefing,
  fetchPendingReminders,
  scheduleReminder,
  type DailyBriefingData,
  type UserProfile,
  type PendingReminder,
} from '@/lib/homeService';

export default function Home() {
  const [greeting] = useState(() => {
    const h = new Date().getHours();
    if (h < 12) return 'Good morning';
    if (h < 18) return 'Good afternoon';
    return 'Good evening';
  });

  const [voiceOpen, setVoiceOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [user, setUser] = useState<UserProfile>({ name: 'Ismail' });
  const [briefing, setBriefing] = useState<DailyBriefingData | null>(null);
  const [reminders, setReminders] = useState<PendingReminder[]>([]);
  const [noticeSaved, setNoticeSaved] = useState(false);

  const loadData = useCallback(async () => {
    try {
      const [u, b, rems] = await Promise.all([
        fetchUserProfile(),
        fetchDailyBriefing(),
        fetchPendingReminders(),
      ]);
      setUser(u);
      setBriefing(b);
      setReminders(rems);
    } catch {
      // Graceful fallback
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const onRefresh = useCallback(async () => {
    setRefreshing(true);
    await loadData();
    setRefreshing(false);
  }, [loadData]);

  const handleRemindMe = async () => {
    if (noticeSaved) return;
    const ok = await scheduleReminder(
      'Follow up with Ahmed',
      'Follow up on the proposal discussed previously',
      new Date(Date.now() + 24 * 60 * 60 * 1000)
    );
    setNoticeSaved(true);
  };

  return (
    <View style={{ flex: 1, backgroundColor: '#F7F8F4' }}>
      {/* ── Gemini-style animated gradient BG (always-on, beneath everything) ── */}
      <AnimatedGradientBG state="idle" />

      {/* Brand Top Bar */}
      <MobileTopBar />

      <ScrollView
        contentContainerStyle={{ paddingTop: 16, paddingBottom: 120, gap: 0 }}
        showsVerticalScrollIndicator={false}
        style={{ flex: 1 }}
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={onRefresh}
            tintColor="#176B5B"
            colors={['#176B5B']}
          />
        }
      >
        {/* Dynamic Greeting */}
        <View className="px-4 mb-6">
          <Text
            className="text-[22px] font-bold text-[#161B19] dark:text-[#F7F8F4]"
            style={{ fontFamily: 'Satoshi-Bold' }}
          >
            {greeting}, {user.name}.
          </Text>
          <Text className="text-sm text-[#7C8581] mt-1 font-medium">
            {briefing?.greeting || "Here's what matters today."}
          </Text>
        </View>

        {/* YOUR DAY — dynamic schedule and obligations */}
        <YourDay
          schedule={briefing?.schedule}
          obligations={briefing?.obligations}
        />

        {/* BRENO NOTICED — dynamic proactive reminder */}
        <BrenoNoticed
          noticeText={
            reminders.length > 0
              ? reminders[0].title
              : 'You mentioned following up with Ahmed tomorrow.'
          }
          promptText={
            noticeSaved
              ? 'Reminder scheduled for tomorrow at 9:00 AM.'
              : reminders.length > 0 && reminders[0].message
              ? reminders[0].message
              : 'Would you like me to set a reminder for you?'
          }
          actionLabel={noticeSaved ? 'Saved ✓' : 'Remind me\ntomorrow'}
          onRemind={handleRemindMe}
        />

        {/* ASK BRENO — mic opens the VoiceScreen */}
        <AskBreno onAsk={() => {}} onMic={() => setVoiceOpen(true)} />
      </ScrollView>

      {/* Voice overlay with ocean wave animation */}
      <VoiceScreen visible={voiceOpen} onClose={() => setVoiceOpen(false)} />
    </View>
  );
}
