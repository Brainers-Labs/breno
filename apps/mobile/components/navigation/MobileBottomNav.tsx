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
import type { BottomTabBarProps } from '@react-navigation/bottom-tabs';

// Adopts the exact PWA mobile bottom navigation spec from:
// apps/web/components/mobile/mobile-bottom-nav.tsx:
// 1. Grouped pill: primary destinations (Library/Home, Memory, Activity, More)
// 2. Floating Add FAB (black/white with Plus icon)
// 3. Floating Ask Breno FAB (violet gradient with Sparkles icon)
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
        {/* 1. Grouped pill: primary destinations */}
        <View
          style={[
            styles.pill,
            {
              backgroundColor: isDark ? '#111111' : '#FAFAFA',
              borderColor: isDark ? '#3D3D3D' : '#DEDEDE',
              shadowOpacity: isDark ? 0.4 : 0.1,
            },
          ]}
        >
          {pillTabs.map((tab) => {
            const active = currentRouteName === tab.name;
            const Icon = tab.icon;

            return (
              <Pressable
                key={tab.name}
                onPress={() => {
                  const event = navigation.emit({
                    type: 'tabPress',
                    target: state.routes.find((r) => r.name === tab.name)?.key || tab.name,
                    canPreventDefault: true,
                  });
                  if (!active && !event.defaultPrevented) {
                    navigation.navigate(tab.name);
                  }
                }}
                style={({ pressed }) => [
                  styles.pillItem,
                  pressed && { opacity: 0.8 },
                ]}
                accessibilityLabel={tab.label}
              >
                <View
                  style={[
                    styles.pillItemInner,
                    active && {
                      backgroundColor: isDark ? '#FAFAFA' : '#0F0F10',
                    },
                  ]}
                >
                  <Icon
                    size={19}
                    color={
                      active
                        ? isDark
                          ? '#0F0F10'
                          : '#FAFAFA'
                        : '#6F6F6F'
                    }
                    strokeWidth={active ? 2.3 : 1.8}
                  />
                </View>
              </Pressable>
            );
          })}

          {/* More button */}
          <Pressable
            onPress={() => setMoreOpen(true)}
            style={({ pressed }) => [
              styles.pillItem,
              pressed && { opacity: 0.8 },
            ]}
            accessibilityLabel="More"
          >
            <View
              style={[
                styles.pillItemInner,
                currentRouteName === 'you' && {
                  backgroundColor: isDark ? '#FAFAFA' : '#0F0F10',
                },
              ]}
            >
              <MoreHorizontal
                size={19}
                color={
                  currentRouteName === 'you'
                    ? isDark
                      ? '#0F0F10'
                      : '#FAFAFA'
                    : '#6F6F6F'
                }
                strokeWidth={currentRouteName === 'you' ? 2.3 : 1.8}
              />
            </View>
          </Pressable>
        </View>

        {/* 2. Floating add-content action button */}
        <Pressable
          onPress={() => setAddOpen(true)}
          style={({ pressed }) => [
            styles.fab,
            pressed && { transform: [{ scale: 0.93 }] },
          ]}
          accessibilityLabel="Add content"
        >
          <View
            style={[
              styles.fabInner,
              {
                backgroundColor: isDark ? '#FAFAFA' : '#0F0F10',
              },
            ]}
          >
            <Plus
              size={22}
              color={isDark ? '#0F0F10' : '#FAFAFA'}
              strokeWidth={2.4}
            />
          </View>
        </Pressable>

        {/* 3. Floating Ask Breno action — violet AI accent */}
        <Pressable
          onPress={() => {
            navigation.navigate('home');
          }}
          style={({ pressed }) => [
            styles.fab,
            pressed && { transform: [{ scale: 0.93 }] },
          ]}
          accessibilityLabel="Ask Breno"
        >
          <LinearGradient
            colors={['#8A5CF6', '#6C3CE9']}
            start={{ x: 0, y: 0 }}
            end={{ x: 1, y: 1 }}
            style={styles.fabInner}
          >
            <Sparkles size={22} color="#FFFFFF" strokeWidth={2} />
          </LinearGradient>
        </Pressable>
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
                backgroundColor: isDark ? '#111111' : '#FAFAFA',
                paddingBottom: Math.max(insets.bottom + 16, 24),
              },
            ]}
          >
            {/* Drag handle */}
            <View style={styles.dragHandleContainer}>
              <View
                style={[
                  styles.dragHandle,
                  { backgroundColor: isDark ? '#3D3D3D' : '#DEDEDE' },
                ]}
              />
            </View>

            {/* Header */}
            <View style={styles.sheetHeader}>
              <Text
                style={[
                  styles.sheetTitle,
                  { color: isDark ? '#FAFAFA' : '#0F0F10' },
                ]}
              >
                More
              </Text>
              <TouchableOpacity
                onPress={() => setMoreOpen(false)}
                style={[
                  styles.closeButton,
                  { backgroundColor: isDark ? '#1E1E1E' : '#EFEFEF' },
                ]}
              >
                <X size={15} color={isDark ? '#B5B5B5' : '#6F6F6F'} />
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
                      { backgroundColor: isDark ? '#1A1A1E' : '#FFFFFF' },
                    ]}
                  >
                    <ItemIcon size={20} color={isDark ? '#FAFAFA' : '#0F0F10'} />
                    <Text
                      style={[
                        styles.gridLabel,
                        { color: isDark ? '#FAFAFA' : '#0F0F10' },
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
                  { backgroundColor: isDark ? '#1A1A1E' : '#FFFFFF' },
                ]}
              >
                <Bell size={20} color={isDark ? '#FAFAFA' : '#0F0F10'} />
                <Text
                  style={[
                    styles.gridLabel,
                    { color: isDark ? '#FAFAFA' : '#0F0F10' },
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
                backgroundColor: isDark ? '#111111' : '#FAFAFA',
                paddingBottom: Math.max(insets.bottom + 16, 24),
              },
            ]}
          >
            <View style={styles.dragHandleContainer}>
              <View
                style={[
                  styles.dragHandle,
                  { backgroundColor: isDark ? '#3D3D3D' : '#DEDEDE' },
                ]}
              />
            </View>
            <View style={styles.sheetHeader}>
              <Text
                style={[
                  styles.sheetTitle,
                  { color: isDark ? '#FAFAFA' : '#0F0F10' },
                ]}
              >
                Add Content
              </Text>
              <TouchableOpacity
                onPress={() => setAddOpen(false)}
                style={[
                  styles.closeButton,
                  { backgroundColor: isDark ? '#1E1E1E' : '#EFEFEF' },
                ]}
              >
                <X size={15} color={isDark ? '#B5B5B5' : '#6F6F6F'} />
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
                      { backgroundColor: isDark ? '#1A1A1E' : '#FFFFFF' },
                    ]}
                  >
                    <ItemIcon size={20} color={isDark ? '#FAFAFA' : '#0F0F10'} />
                    <Text
                      style={[
                        styles.gridLabel,
                        { color: isDark ? '#FAFAFA' : '#0F0F10' },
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
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 10,
    paddingHorizontal: 16,
    zIndex: 50,
  },
  pill: {
    flexDirection: 'row',
    alignItems: 'center',
    height: 56,
    paddingHorizontal: 8,
    gap: 4,
    borderRadius: 28,
    borderWidth: 1,
    shadowOffset: { width: 0, height: 4 },
    shadowRadius: 12,
    elevation: 8,
  },
  pillItem: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pillItemInner: {
    width: 40,
    height: 40,
    borderRadius: 20,
    alignItems: 'center',
    justifyContent: 'center',
  },
  fab: {
    width: 56,
    height: 56,
    borderRadius: 28,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.15,
    shadowRadius: 10,
    elevation: 8,
  },
  fabInner: {
    width: 56,
    height: 56,
    borderRadius: 28,
    alignItems: 'center',
    justifyContent: 'center',
    overflow: 'hidden',
  },
  modalOverlay: {
    flex: 1,
    backgroundColor: 'rgba(15, 15, 16, 0.55)',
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
