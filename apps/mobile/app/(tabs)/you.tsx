import { View, Text, ScrollView, Pressable } from 'react-native';
import { MobileTopBar } from '@/components/navigation/MobileTopBar';
import { useRouter } from 'expo-router';

export default function You() {
  const router = useRouter();
  return (
    <View style={{ flex: 1, backgroundColor: '#FAFAFA' }} className="bg-[#FAFAFA] dark:bg-[#0F0F10]">
      <MobileTopBar />
      <ScrollView
        style={{ flex: 1 }}
        contentContainerStyle={{ paddingTop: 16, paddingBottom: 120, paddingHorizontal: 16 }}
      >
        <Text className="text-2xl font-bold text-[#0F0F10] dark:text-[#FAFAFA]" style={{ fontFamily: 'Satoshi-Bold' }}>
          You
        </Text>
        <Text className="text-sm text-[#6F6F6F] mt-2">Profile, settings, workspace switcher.</Text>
        <Pressable onPress={() => router.push('/profile' as any)} className="mt-6 rounded-2xl bg-[#0F0F10] dark:bg-[#FAFAFA] p-4">
          <Text className="text-white dark:text-[#0F0F10] font-semibold text-center">Open Profile</Text>
        </Pressable>
      </ScrollView>
    </View>
  );
}
