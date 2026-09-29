import React, { useState } from 'react';
import {
  View,
  Text,
  Pressable,
  Modal,
  StyleSheet,
  TouchableOpacity,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useColorScheme } from 'react-native';
import { LinearGradient } from 'expo-linear-gradient';
import {
  LayoutGrid,
  Brain,
  Activity,
  MoreHorizontal,
  Plus,
  Sparkles,
  Video,
  Bot,
  Network,
  Download,
  User,
  Settings,
  Bell,
  X,
  FileText,
  Mic,
  Link2,
} from 'lucide-react-native';

interface BottomTabBarProps {
  state: {
    index: number;
    routes: Array<{ key: string; name: string }>;
  };
  descriptors?: Record<string, any>;
  navigation: {
    navigate: (name: string) => void;
    emit: (event: any) => any;
  };
}

// Adopts the exact PWA mobile bottom navigation spec from:
// apps/web/components/mobile/mobile-bottom-nav.tsx:
// 1. Grouped pill: primary destinations (Library/Home, Memory, Activity, More)
// 2. Floating Add FAB (black/white with Plus icon)
// 3. Floating Ask Breno FAB (emerald gradient with Sparkles icon)
export function MobileBottomNav({ state, descriptors, navigation }: BottomTabBarProps) {
  const insets = useSafeAreaInsets();
  const scheme = useColorScheme();
  const isDark = scheme === 'dark';

  const [moreOpen, setMoreOpen] = useState(false);
  const [addOpen, setAddOpen] = useState(false);

  // Primary destinations inside the pill
  const pillTabs = [
    { name: 'home', label: 'Library', icon: LayoutGrid },
    { name: 'memory', label: 'Memory', icon: Brain },
    { name: 'activity', label: 'Activity', icon: Activity },
  ];

  // Secondary items matching PWA MORE_ITEMS in apps/web/components/mobile/mobile-bottom-nav.tsx
  const moreItems = [
    { label: 'Meetings', icon: Video, action: () => setMoreOpen(false) },
    { label: 'Agents', icon: Bot, action: () => setMoreOpen(false) },
    { label: 'Knowledge Map', icon: Network, action: () => { setMoreOpen(false); navigation.navigate('memory'); } },
    { label: 'Portability', icon: Download, action: () => setMoreOpen(false) },
    { label: 'Profile', icon: User, action: () => { setMoreOpen(false); navigation.navigate('you'); } },
    { label: 'Settings', icon: Settings, action: () => setMoreOpen(false) },
  ];

  const currentRouteName = state.routes[state.index]?.name || 'home';

  return (
    <>
      <View
        pointerEvents="box-none"
        style={[
          styles.container,
          {
            paddingBottom: Math.max(insets.bottom + 8, 16),
          },
        ]}
      >
        {/* Unified full-width bottom bar matching Ask Breno chat bar */}
        <View
          style={[
            styles.bar,
            {
              backgroundColor: isDark ? '#0D2924' : '#FFFFFF',
              borderColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E5EBE7',
              shadowOpacity: isDark ? 0.35 : 0.08,
            },
          ]}
        >
          {/* Tab 1: Home / Library */}
          <Pressable
            onPress={() => {
              if (currentRouteName !== 'home') navigation.navigate('home');
            }}
            style={styles.tabItem}
            accessibilityLabel="Library"
          >
            <View
              style={[
                styles.tabItemInner,
                currentRouteName === 'home' && {
                  backgroundColor: isDark ? 'rgba(23, 107, 91, 0.25)' : '#CDEDE0',
                },
              ]}
            >
              <LayoutGrid
                size={20}
                color={currentRouteName === 'home' ? '#176B5B' : isDark ? '#7C8581' : '#9BA8A3'}
                strokeWidth={currentRouteName === 'home' ? 2.2 : 1.8}
              />
            </View>
          </Pressable>

          {/* Tab 2: Memory */}
          <Pressable
            onPress={() => {
              if (currentRouteName !== 'memory') navigation.navigate('memory');
            }}
            style={styles.tabItem}
            accessibilityLabel="Memory"
          >
            <View
              style={[
                styles.tabItemInner,
                currentRouteName === 'memory' && {
                  backgroundColor: isDark ? 'rgba(23, 107, 91, 0.25)' : '#CDEDE0',
                },
              ]}
            >
              <Brain
                size={20}
                color={currentRouteName === 'memory' ? '#176B5B' : isDark ? '#7C8581' : '#9BA8A3'}
                strokeWidth={currentRouteName === 'memory' ? 2.2 : 1.8}
              />
            </View>
          </Pressable>

          {/* Center Action: Add */}
          <Pressable
            onPress={() => setAddOpen(true)}
            style={({ pressed }) => [
              styles.centerAddBtn,
              pressed && { transform: [{ scale: 0.92 }] },
            ]}
            accessibilityLabel="Add content"
          >
            <LinearGradient
              colors={['#0D2924', '#176B5B']}
              start={{ x: 0, y: 0 }}
              end={{ x: 1, y: 1 }}
              style={styles.centerAddInner}
            >
              <Plus size={20} color="#FFFFFF" strokeWidth={2.4} />
            </LinearGradient>
          </Pressable>

          {/* Tab 3: Activity */}
          <Pressable
            onPress={() => {
              if (currentRouteName !== 'activity') navigation.navigate('activity');
            }}
            style={styles.tabItem}
            accessibilityLabel="Activity"
          >
            <View
              style={[
                styles.tabItemInner,
                currentRouteName === 'activity' && {
                  backgroundColor: isDark ? 'rgba(23, 107, 91, 0.25)' : '#CDEDE0',
                },
              ]}
            >
              <Activity
                size={20}
                color={currentRouteName === 'activity' ? '#176B5B' : isDark ? '#7C8581' : '#9BA8A3'}
                strokeWidth={currentRouteName === 'activity' ? 2.2 : 1.8}
              />
            </View>
          </Pressable>

          {/* Tab 4: More */}
          <Pressable
            onPress={() => setMoreOpen(true)}
            style={styles.tabItem}
            accessibilityLabel="More options"
          >
            <View
              style={[
                styles.tabItemInner,
                currentRouteName === 'you' && {
                  backgroundColor: isDark ? 'rgba(23, 107, 91, 0.25)' : '#CDEDE0',
                },
              ]}
            >
              <MoreHorizontal
                size={20}
                color={currentRouteName === 'you' ? '#176B5B' : isDark ? '#7C8581' : '#9BA8A3'}
                strokeWidth={currentRouteName === 'you' ? 2.2 : 1.8}
              />
            </View>
          </Pressable>
        </View>
      </View>

      {/* More Bottom Sheet (PWA-style) */}
      <Modal
        visible={moreOpen}
        transparent
        animationType="fade"
        onRequestClose={() => setMoreOpen(false)}
      >
        <View style={styles.modalOverlay}>
          <TouchableOpacity
            style={StyleSheet.absoluteFill}
            activeOpacity={1}
            onPress={() => setMoreOpen(false)}
          />
          <View
            style={[
              styles.sheetContainer,
              {
                backgroundColor: isDark ? '#0D2924' : '#F7F8F4',
                paddingBottom: Math.max(insets.bottom + 16, 24),
              },
            ]}
          >
            {/* Drag handle */}
            <View style={styles.dragHandleContainer}>
              <View
                style={[
                  styles.dragHandle,
                  { backgroundColor: isDark ? 'rgba(205, 237, 224, 0.20)' : '#D0D8D4' },
                ]}
              />
            </View>

            {/* Header */}
            <View style={styles.sheetHeader}>
              <Text
                style={[
                  styles.sheetTitle,
                  { color: isDark ? '#F7F8F4' : '#161B19' },
                ]}
              >
                More
              </Text>
              <TouchableOpacity
                onPress={() => setMoreOpen(false)}
                style={[
                  styles.closeButton,
                  { backgroundColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E8EFEB' },
                ]}
              >
                <X size={15} color={isDark ? '#CDEDE0' : '#4D5753'} />
              </TouchableOpacity>
            </View>

            {/* Grid */}
            <View style={styles.moreGrid}>
              {moreItems.map((item, idx) => {
                const ItemIcon = item.icon;
                return (
                  <TouchableOpacity
                    key={idx}
                    onPress={item.action}
                    style={[
                      styles.gridItem,
                      {
                        backgroundColor: isDark ? '#112F29' : '#FFFFFF',
                        borderColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E5EBE7',
                      },
                    ]}
                  >
                    <ItemIcon size={20} color={isDark ? '#CDEDE0' : '#161B19'} />
                    <Text
                      style={[
                        styles.gridLabel,
                        { color: isDark ? '#F7F8F4' : '#161B19' },
                      ]}
                    >
                      {item.label}
                    </Text>
                  </TouchableOpacity>
                );
              })}
              {/* Alerts item */}
              <TouchableOpacity
                onPress={() => setMoreOpen(false)}
                style={[
                  styles.gridItem,
                  {
                    backgroundColor: isDark ? '#112F29' : '#FFFFFF',
                    borderColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E5EBE7',
                  },
                ]}
              >
                <Bell size={20} color={isDark ? '#CDEDE0' : '#161B19'} />
                <Text
                  style={[
                    styles.gridLabel,
                    { color: isDark ? '#F7F8F4' : '#161B19' },
                  ]}
                >
                  Alerts
                </Text>
              </TouchableOpacity>
            </View>
          </View>
        </View>
      </Modal>

      {/* Add Content Bottom Sheet */}
      <Modal
        visible={addOpen}
        transparent
        animationType="fade"
        onRequestClose={() => setAddOpen(false)}
      >
        <View style={styles.modalOverlay}>
          <TouchableOpacity
            style={StyleSheet.absoluteFill}
            activeOpacity={1}
            onPress={() => setAddOpen(false)}
          />
          <View
            style={[
              styles.sheetContainer,
              {
                backgroundColor: isDark ? '#0D2924' : '#F7F8F4',
                paddingBottom: Math.max(insets.bottom + 16, 24),
              },
            ]}
          >
            <View style={styles.dragHandleContainer}>
              <View
                style={[
                  styles.dragHandle,
                  { backgroundColor: isDark ? 'rgba(205, 237, 224, 0.20)' : '#D0D8D4' },
                ]}
              />
            </View>
            <View style={styles.sheetHeader}>
              <Text
                style={[
                  styles.sheetTitle,
                  { color: isDark ? '#F7F8F4' : '#161B19' },
                ]}
              >
                Add Content
              </Text>
              <TouchableOpacity
                onPress={() => setAddOpen(false)}
                style={[
                  styles.closeButton,
                  { backgroundColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E8EFEB' },
                ]}
              >
                <X size={15} color={isDark ? '#CDEDE0' : '#4D5753'} />
              </TouchableOpacity>
            </View>

            <View style={styles.moreGrid}>
              {[
                { label: 'Note', icon: FileText },
                { label: 'Audio / Voice', icon: Mic },
                { label: 'Link / Web', icon: Link2 },
                { label: 'Meeting', icon: Video },
              ].map((item, idx) => {
                const ItemIcon = item.icon;
                return (
                  <TouchableOpacity
                    key={idx}
                    onPress={() => setAddOpen(false)}
                    style={[
                      styles.gridItem,
                      {
                        backgroundColor: isDark ? '#112F29' : '#FFFFFF',
                        borderColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E5EBE7',
                      },
                    ]}
                  >
                    <ItemIcon size={20} color={isDark ? '#CDEDE0' : '#161B19'} />
                    <Text
                      style={[
                        styles.gridLabel,
                        { color: isDark ? '#F7F8F4' : '#161B19' },
                      ]}
                    >
                      {item.label}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>
          </View>
        </View>
      </Modal>
    </>
  );
}

const styles = StyleSheet.create({
  container: {
    position: 'absolute',
    bottom: 0,
    left: 0,
    right: 0,
    paddingHorizontal: 16,
    zIndex: 50,
  },
  bar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    height: 56,
    borderRadius: 28,
    borderWidth: 1,
    paddingHorizontal: 8,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowRadius: 12,
    elevation: 8,
  },
  tabItem: {
    flex: 1,
    height: 48,
    alignItems: 'center',
    justifyContent: 'center',
  },
  tabItemInner: {
    width: 44,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
  },
  centerAddBtn: {
    width: 42,
    height: 42,
    borderRadius: 21,
    alignItems: 'center',
    justifyContent: 'center',
    marginHorizontal: 4,
    shadowColor: '#176B5B',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.25,
    shadowRadius: 6,
    elevation: 4,
  },
  centerAddInner: {
    width: 42,
    height: 42,
    borderRadius: 21,
    alignItems: 'center',
    justifyContent: 'center',
  },
  modalOverlay: {
    flex: 1,
    backgroundColor: 'rgba(7, 20, 18, 0.65)',
    justifyContent: 'flex-end',
  },
  sheetContainer: {
    borderTopLeftRadius: 28,
    borderTopRightRadius: 28,
    paddingHorizontal: 20,
    paddingTop: 10,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: -4 },
    shadowOpacity: 0.15,
    shadowRadius: 16,
    elevation: 16,
  },
  dragHandleContainer: {
    alignItems: 'center',
    paddingVertical: 8,
  },
  dragHandle: {
    width: 36,
    height: 4,
    borderRadius: 2,
  },
  sheetHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: 10,
    marginBottom: 8,
  },
  sheetTitle: {
    fontSize: 16,
    fontFamily: 'Satoshi-Bold',
    fontWeight: '700',
  },
  closeButton: {
    width: 28,
    height: 28,
    borderRadius: 14,
    alignItems: 'center',
    justifyContent: 'center',
  },
  moreGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 10,
    justifyContent: 'space-between',
  },
  gridItem: {
    width: '31%',
    aspectRatio: 1.1,
    borderRadius: 16,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    padding: 8,
    borderWidth: 1,
    borderColor: 'rgba(0, 0, 0, 0.04)',
  },
  gridLabel: {
    fontSize: 11,
    fontFamily: 'Satoshi-Medium',
    fontWeight: '600',
    textAlign: 'center',
  },
});
export default MobileBottomNav;
