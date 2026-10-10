import React, { useState } from 'react';
import {
  View,
  Text,
  Pressable,
  TextInput,
  Modal,
  StyleSheet,
  TouchableOpacity,
  Image,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useColorScheme } from 'react-native';
import {
  Search,
  Bell,
  Check,
  ChevronDown,
  Building2,
  User as UserIcon,
  X,
} from 'lucide-react-native';

export function MobileTopBar() {
  const insets = useSafeAreaInsets();
  const scheme = useColorScheme();
  const isDark = scheme === 'dark';

  const [workspaceModalOpen, setWorkspaceModalOpen] = useState(false);
  const [activeWorkspace, setActiveWorkspace] = useState('Personal');
  const [searchModalOpen, setSearchModalOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');

  const workspaces = [
    { id: 'personal', name: 'Personal', type: 'personal' },
    { id: 'org-brainers', name: 'Brainers Lab', type: 'organization' },
  ];

  return (
    <>
      <View
        style={[
          styles.header,
          {
            paddingTop: insets.top + 8,
            backgroundColor: isDark ? '#071412' : '#F7F8F4',
            borderBottomColor: isDark ? 'rgba(205, 237, 224, 0.08)' : '#E5EBE7',
          },
        ]}
      >
        <View style={styles.topRow}>
          {/* Brand Logo */}
          <Pressable
            onPress={() => setWorkspaceModalOpen(true)}
            style={styles.brandContainer}
            accessibilityLabel="Workspace switch"
          >
            <Image
              source={isDark ? require('@/assets/logo-full-dark.png') : require('@/assets/logo-full-light.png')}
              style={styles.brandLogo}
              resizeMode="contain"
            />
          </Pressable>

          {/* Right Actions: Search, Notifications, Avatar */}
          <View style={styles.actionsContainer}>
            {/* Search Button */}
            <Pressable
              onPress={() => setSearchModalOpen(true)}
              style={({ pressed }) => [
                styles.iconButton,
                {
                  backgroundColor: isDark ? '#0D2924' : '#E8EFEB',
                  opacity: pressed ? 0.75 : 1,
                },
              ]}
              accessibilityLabel="Search"
            >
              <Search size={16} color={isDark ? '#CDEDE0' : '#3D3D3D'} />
            </Pressable>

            {/* Notification Bell */}
            <Pressable
              style={({ pressed }) => [
                styles.iconButton,
                {
                  backgroundColor: isDark ? '#0D2924' : '#E8EFEB',
                  opacity: pressed ? 0.75 : 1,
                },
              ]}
              accessibilityLabel="Alerts"
            >
              <Bell size={16} color={isDark ? '#CDEDE0' : '#3D3D3D'} />
            </Pressable>

            {/* User Profile Avatar with Initial */}
            <Pressable
              style={({ pressed }) => [
                styles.avatarButton,
                {
                  backgroundColor: isDark ? '#176B5B' : '#0D2924',
                  opacity: pressed ? 0.85 : 1,
                },
              ]}
              accessibilityLabel="Profile"
            >
              <Text
                style={[
                  styles.avatarText,
                  { color: '#FFFFFF' },
                ]}
              >
                I
              </Text>
            </Pressable>
          </View>
        </View>
      </View>

      {/* Workspace Switcher Modal */}
      <Modal
        visible={workspaceModalOpen}
        transparent
        animationType="fade"
        onRequestClose={() => setWorkspaceModalOpen(false)}
      >
        <View style={styles.modalOverlay}>
          <TouchableOpacity
            style={StyleSheet.absoluteFill}
            activeOpacity={1}
            onPress={() => setWorkspaceModalOpen(false)}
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
                Workspaces
              </Text>
              <TouchableOpacity
                onPress={() => setWorkspaceModalOpen(false)}
                style={[
                  styles.closeButton,
                  { backgroundColor: isDark ? 'rgba(205, 237, 224, 0.10)' : '#E8EFEB' },
                ]}
              >
                <X size={15} color={isDark ? '#CDEDE0' : '#4D5753'} />
              </TouchableOpacity>
            </View>

            <View style={styles.workspaceList}>
              {workspaces.map((ws) => {
                const selected = activeWorkspace === ws.name;
                return (
                  <TouchableOpacity
                    key={ws.id}
                    onPress={() => {
                      setActiveWorkspace(ws.name);
                      setWorkspaceModalOpen(false);
                    }}
                    style={[
                      styles.workspaceItem,
                      {
                        backgroundColor: isDark ? '#112F29' : '#FFFFFF',
                        borderColor: selected
                          ? '#176B5B'
                          : isDark
                            ? 'rgba(205, 237, 224, 0.10)'
                            : '#E5EBE7',
                      },
                    ]}
                  >
                    <View style={styles.wsInfo}>
                      <View
                        style={[
                          styles.wsIconCircle,
                          { backgroundColor: isDark ? '#0D2924' : '#E8EFEB' },
                        ]}
                      >
                        {ws.type === 'personal' ? (
                          <UserIcon
                            size={16}
                            color={isDark ? '#CDEDE0' : '#161B19'}
                          />
                        ) : (
                          <Building2
                            size={16}
                            color={isDark ? '#CDEDE0' : '#161B19'}
                          />
                        )}
                      </View>
                      <Text
                        style={[
                          styles.wsName,
                          { color: isDark ? '#F7F8F4' : '#161B19' },
                        ]}
                      >
                        {ws.name}
                      </Text>
                    </View>
                    {selected && (
                      <Check
                        size={18}
                        color="#176B5B"
                        strokeWidth={2.5}
                      />
                    )}
                  </TouchableOpacity>
                );
              })}
            </View>
          </View>
        </View>
      </Modal>

      {/* Search Modal */}
      <Modal
        visible={searchModalOpen}
        transparent
        animationType="slide"
        onRequestClose={() => setSearchModalOpen(false)}
      >
        <View
          style={[
            styles.searchOverlay,
            {
              backgroundColor: isDark ? '#071412' : '#F7F8F4',
              paddingTop: insets.top + 8,
            },
          ]}
        >
          <View style={styles.searchTopBar}>
            <View
              style={[
                styles.searchInputContainer,
                {
                  backgroundColor: isDark ? '#0D2924' : '#FFFFFF',
                  borderColor: isDark ? 'rgba(205, 237, 224, 0.12)' : '#E5EBE7',
                },
              ]}
            >
              <Search size={16} color={isDark ? '#8FD8BF' : '#6F6F6F'} />
              <TextInput
                autoFocus
                value={searchQuery}
                onChangeText={setSearchQuery}
                placeholder="Search your knowledge base..."
                placeholderTextColor={isDark ? '#7C8581' : '#9BA8A3'}
                style={[
                  styles.searchInput,
                  { color: isDark ? '#F7F8F4' : '#161B19' },
                ]}
              />
            </View>
            <TouchableOpacity
              onPress={() => setSearchModalOpen(false)}
              style={styles.cancelSearchButton}
            >
              <Text
                style={[
                  styles.cancelSearchText,
                  { color: isDark ? '#8FD8BF' : '#176B5B' },
                ]}
              >
                Cancel
              </Text>
            </TouchableOpacity>
          </View>

          <View style={styles.searchPrompt}>
            <Text
              style={[
                styles.searchPromptText,
                { color: isDark ? '#7C8581' : '#9BA8A3' },
              ]}
            >
              Search notes, meetings, and commitments...
            </Text>
          </View>
        </View>
      </Modal>
    </>
  );
}

const styles = StyleSheet.create({
  header: {
    paddingHorizontal: 16,
    paddingBottom: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  topRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    minHeight: 44,
  },
  brandContainer: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  brandLogo: {
    width: 95,
    height: 28,
  },
  workspacePill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: 10,
    paddingVertical: 4.5,
    borderRadius: 20,
    borderWidth: 1,
  },
  workspaceText: {
    fontSize: 12,
    fontFamily: 'Satoshi-Medium',
    fontWeight: '600',
  },
  actionsContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  iconButton: {
    width: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarButton: {
    width: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: {
    fontSize: 14,
    fontFamily: 'Satoshi-Bold',
    fontWeight: '700',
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
    marginBottom: 12,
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
  workspaceList: {
    gap: 10,
  },
  workspaceItem: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    padding: 14,
    borderRadius: 16,
    borderWidth: 1.5,
  },
  wsInfo: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  wsIconCircle: {
    width: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
  },
  wsName: {
    fontSize: 14,
    fontFamily: 'Satoshi-Medium',
    fontWeight: '600',
  },
  searchOverlay: {
    flex: 1,
    paddingHorizontal: 16,
  },
  searchTopBar: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    marginBottom: 20,
  },
  searchInputContainer: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    height: 44,
    paddingHorizontal: 12,
    borderRadius: 12,
    borderWidth: 1,
    gap: 8,
  },
  searchInput: {
    flex: 1,
    fontSize: 14,
    fontFamily: 'Satoshi-Regular',
  },
  cancelSearchButton: {
    paddingVertical: 8,
  },
  cancelSearchText: {
    fontSize: 14,
    fontFamily: 'Satoshi-Medium',
    fontWeight: '600',
  },
  searchPrompt: {
    alignItems: 'center',
    paddingTop: 40,
  },
  searchPromptText: {
    fontSize: 14,
    fontFamily: 'Satoshi-Regular',
  },
});
export default MobileTopBar;
