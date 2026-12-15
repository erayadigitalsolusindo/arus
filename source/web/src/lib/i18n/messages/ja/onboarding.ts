import type { Messages } from '../../types.ts';

const onboarding: Messages['onboarding'] = {
  docTitle: '初期設定 | ACIRABA',
  title: 'ARUS をセットアップ',
  subtitle: 'アプリをすぐ使えるようにするための簡単な手順です。',
  skip: 'セットアップをスキップ',
  back: '戻る',
  next: '次へ',
  stepOf: 'ステップ {n} / {total}',
  steps: { email: 'メール', ready: '準備状況', done: '完了' },
  email: {
    title: 'メールアドレスの確認',
    text: '{email} に確認リンクを送信しました。どの端末で開いても構いません。このページは自動で更新されます。',
    verified: 'メール {email} は確認済みです。',
    waiting: '確認を待っています…',
    resend: 'メールを再送',
    sending: '送信中…',
    sent: 'メールを送信しました。受信トレイと迷惑メールをご確認ください。',
    later: '後で確認して先に進む'
  },
  ready: {
    title: '店舗の準備を確認',
    text: '現在のデータに基づく確認です。',
    outlet: '最初の店舗を作成済み',
    items: '最初の商品を追加済み',
    itemsHint: 'レジで販売できるよう商品を追加してください。今でも後でも構いません。',
    addItems: '商品を追加'
  },
  done: {
    title: '準備完了',
    text: 'ARUS のセットアップが完了しました。設定はいつでもメニューから変更できます。',
    start: 'ARUS を使い始める',
    saving: '保存中…',
    failed: '保存できませんでした。再試行してください。'
  }
};

export default onboarding;
