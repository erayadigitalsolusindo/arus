import type { Messages } from '../../types.ts';

const shell: Messages['shell'] = {
  openMenu: 'Open menu',
  closeMenu: 'Close menu',
  expandSidebar: 'Expand sidebar',
  collapseSidebar: 'Collapse sidebar',
  tabs: 'Page tabs',
  closeTab: 'Close tab',
  tabMenu: {
    close: 'Close tab',
    closeOthers: 'Close other tabs',
    closeRight: 'Close tabs to the right',
    closeAll: 'Close all tabs'
  },
  unsaved: {
    title: 'Unsaved changes',
    body: 'This form has not been saved and its contents will be lost if you close the tab. Discard changes?',
    stay: 'Stay here',
    discard: 'Discard changes',
    restored: 'Your unsaved draft was restored. It is kept while this tab stays open; images/photos must be picked again.'
  },
  mainNav: 'Main navigation',
  menu: {
    title: 'All Menus',
    search: 'Search menus or features…',
    all: 'All',
    found: { one: '{count} menu found', other: '{count} menus found' },
    empty: 'No menu found',
    emptyHint: 'Try another word, such as “stock”, “payable”, or “return”.',
    clear: 'Clear search'
  },
  sidebar: 'Sidebar',
  shortcuts: {
    title: 'FEATURE SHORTCUTS',
    target: 'Destination',
    targetPh: 'Choose a menu…',
    customUrl: 'Other address (URL)…',
    manage: 'Manage',
    done: 'Done',
    empty: 'No shortcuts yet.',
    add: 'Add shortcut',
    edit: 'Edit shortcut',
    remove: 'Remove shortcut',
    name: 'Feature name',
    url: 'Feature URL',
    icon: 'Icon',
    upload: 'Upload icon',
    removeIcon: 'Remove icon',
    iconHint: 'PNG, JPG, or WebP up to 128 KB. Stored on the server and available across devices.',
    iconInvalid: 'Choose a PNG, JPG, or WebP image up to 128 KB.',
    urlInvalid: 'Enter a name and valid URL (app path or HTTP/HTTPS address).',
    limit: 'You can add up to 8 shortcuts.',
    loading: 'Loading shortcuts…',
    loadFailed: 'Could not load shortcuts from the server.',
    saveFailed: 'Could not save shortcuts to your account.',
    retry: 'Try again'
  },
  notifications: 'Notifications',
  noNotifications: 'No notifications yet.',
  profile: 'Profile',
  settings: 'Ecosystem',
  ecosystem: {
    title: 'Eraya Ecosystem',
    checking: 'CHECKING',
    checkingDetails: 'Checking this tenant’s EraPay membership…',
    unknown: 'STATUS UNKNOWN',
    active: 'ACTIVE',
    inactive: 'INACTIVE',
    intro: 'Connect this business to EraPay. The same tenant will never be created twice.',
    acceptTerms: 'I agree to EraPay’s terms and request a merchant account for this business.',
    ownerInvite: 'A new account will receive an email to set a password. The business owner email will have the Owner role.',
    activate: 'Activate EraPay',
    activating: 'Connecting…',
    ownerConnected: 'This tenant is connected to EraPay as Merchant Owner.',
    reviewPending: 'The EraPay merchant is still awaiting email verification and EraPay approval. ACTIVE here means the tenant link succeeded.',
    retry: 'Retry',
    enter: 'Go to ERAPAY',
    entering: 'Opening EraPay…',
    iasIntro: 'The accounting app. Sign in with the same Eraya account; if you signed in to ARUS with Eraya, you do not need to type your password again.',
    iasEnter: 'Go to IAS',
    iasJournals: 'Set up journals to IAS'
  },
  signOut: 'Sign out',
  currentOutlet: 'Current Outlet',
  allOutlets: 'All Outlets',
  allOutletsShort: 'all',
  switchOutlet: 'Switch outlet?',
  server: {
    checking: 'Checking server…',
    online: 'Server online',
    degraded: 'Server degraded',
    offline: 'Server unreachable'
  }
};

export default shell;
