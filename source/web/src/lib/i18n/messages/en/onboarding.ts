import type { Messages } from '../../types.ts';

const onboarding: Messages['onboarding'] = {
  docTitle: 'Initial setup | ACIRABA',
  title: 'Set up your ARUS',
  subtitle: 'A few quick steps to get the app ready to use.',
  skip: 'Skip setup',
  back: 'Back',
  next: 'Next',
  stepOf: 'Step {n} of {total}',
  steps: { email: 'Email', ready: 'Readiness', done: 'Done' },
  email: {
    title: 'Confirm your email',
    text: 'We sent a verification link to {email}. Open it on any device; this page will update by itself.',
    verified: 'Email {email} is verified.',
    waiting: 'Waiting for confirmation…',
    resend: 'Resend email',
    sending: 'Sending…',
    sent: 'Email sent. Check your inbox and spam folder.',
    later: 'Continue for now, verify later'
  },
  ready: {
    title: 'Make sure the store is ready',
    text: 'These checks come from your current data.',
    outlet: 'First outlet created',
    items: 'First item added',
    itemsHint: 'Add items so the cashier can sell. You can do it now or later.',
    addItems: 'Add items'
  },
  done: {
    title: 'All set',
    text: 'ARUS is set up. You can change everything at any time from the menu.',
    start: 'Start using ARUS',
    saving: 'Saving…',
    failed: 'Could not save. Try again.'
  }
};

export default onboarding;
