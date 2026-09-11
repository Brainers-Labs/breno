import { Tabs } from 'expo-router';
import { MobileBottomNav } from '@/components/navigation/MobileBottomNav';

export default function TabsLayout() {
  return (
    <Tabs
      tabBar={(props) => <MobileBottomNav {...props} />}
      screenOptions={{
        headerShown: false,
      }}
    >
      <Tabs.Screen
        name="home"
        options={{
          title: 'Home',
        }}
      />
      <Tabs.Screen
        name="memory"
        options={{
          title: 'Memory',
        }}
      />
      <Tabs.Screen
        name="activity"
        options={{
          title: 'Activity',
        }}
      />
      <Tabs.Screen
        name="you"
        options={{
          title: 'You',
        }}
      />
    </Tabs>
  );
}
