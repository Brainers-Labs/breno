import { View, Text, ScrollView, Pressable } from 'react-native';
import { MobileTopBar } from '@/components/navigation/MobileTopBar';
import { useRouter } from 'expo-router';

export default function You() {
  const router = useRouter();
  return (
    <View style={{ flex: 1, backgroundColor: '#F7F8F4' }} className="bg-[#F7F8F4] dark:bg-[#071412]">
      <MobileTopBar />
      <ScrollView
        style={{ flex: 1 }}
        contentContainerStyle={{ paddingTop: 16, paddingBottom: 120, paddingHorizontal: 16 }}
      >
        <Text className="text-2xl font-bold text-[#161B19] dark:text-[#F7F8F4]" style={{ fontFamily: 'Satoshi-Bold' }}>
          You
        </Text>
        <Text className="text-sm text-[#4D5753] dark:text-[#9BA8A3] mt-2">Profile, settings, workspace switcher.</Text>
        <Pressable onPress={() => router.push('/profile' as any)} className="mt-6 rounded-2xl bg-[#176B5B] active:bg-[#21816E] p-4 shadow-sm">
          <Text className="text-white font-semibold text-center">Open Profile</Text>
        </Pressable>
      </ScrollView>
    </View>
  );
}
