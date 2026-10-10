import { View, Text, ScrollView } from 'react-native';
import { MobileTopBar } from '@/components/navigation/MobileTopBar';

export default function Memory() {
  return (
    <View style={{ flex: 1, backgroundColor: '#F7F8F4' }} className="bg-[#F7F8F4] dark:bg-[#071412]">
      <MobileTopBar />
      <ScrollView
        style={{ flex: 1 }}
        contentContainerStyle={{ paddingTop: 16, paddingBottom: 120, paddingHorizontal: 16 }}
      >
        <Text className="text-2xl font-bold text-[#161B19] dark:text-[#F7F8F4]" style={{ fontFamily: 'Satoshi-Bold' }}>
          Memory
        </Text>
        <Text className="text-sm text-[#4D5753] dark:text-[#9BA8A3] mt-2">Your knowledge graph — people, projects, decisions.</Text>
        <View className="mt-6 rounded-2xl border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] p-6 bg-white dark:bg-[#0D2924]">
          <Text className="text-sm text-[#4D5753] dark:text-[#9BA8A3]">Graph view coming — reuse apps/web/components/graph/graph-canvas.tsx via WebView or native force layout.</Text>
        </View>
      </ScrollView>
    </View>
  );
}
