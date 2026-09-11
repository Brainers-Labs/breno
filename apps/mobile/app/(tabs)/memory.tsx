import { View, Text, ScrollView } from 'react-native';
import { MobileTopBar } from '@/components/navigation/MobileTopBar';

export default function Memory() {
  return (
    <View style={{ flex: 1, backgroundColor: '#FAFAFA' }} className="bg-[#FAFAFA] dark:bg-[#0F0F10]">
      <MobileTopBar />
      <ScrollView
        style={{ flex: 1 }}
        contentContainerStyle={{ paddingTop: 16, paddingBottom: 120, paddingHorizontal: 16 }}
      >
        <Text className="text-2xl font-bold text-[#0F0F10] dark:text-[#FAFAFA]" style={{ fontFamily: 'Satoshi-Bold' }}>
          Memory
        </Text>
        <Text className="text-sm text-[#6F6F6F] mt-2">Your knowledge graph — people, projects, decisions.</Text>
        <View className="mt-6 rounded-2xl border border-[#EFEFEF] dark:border-[#3D3D3D] p-6 bg-white dark:bg-[#111]">
          <Text className="text-sm text-[#6F6F6F]">Graph view coming — reuse apps/web/components/graph/graph-canvas.tsx via WebView or native force layout.</Text>
        </View>
      </ScrollView>
    </View>
  );
}
