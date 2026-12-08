import type { Messages } from '../../types.ts';

const consignment: Messages['consignment'] = {
  owners: {
    docTitle: '商品の所有者 | ACIRABA',
    title: '商品の所有者',
    subtitle: '委託商品の所有者。商品の売上は、店舗手数料を差し引いた所有者への未払金になります。ログインアカウントではありません。',
    add: '所有者を追加',
    edit: '所有者を編集',
    search: '名前を検索…',
    phone: '電話',
    note: 'メモ',
    commission: '店舗手数料（%）',
    commissionHint: '販売価格のうち店舗の取り分（0〜100）。売上をすべて所有者が受け取る場合は 0 を入力します。'
  },
  field: {
    owner: '商品の所有者',
    ownerHint: '店舗自身の商品の場合は空欄にします。'
  },
  report: {
    docTitle: '委託販売 | ACIRABA',
    title: '委託販売',
    subtitle: '委託商品の売上と、店舗が各所有者に支払うべき金額。',
    period: '期間',
    owner: '所有者',
    gross: '売上',
    commission: '店舗手数料',
    share: '所有者の取り分',
    returned: '返品',
    paid: '支払済み',
    balance: '未払金',
    total: '合計',
    pay: '支払う',
    history: '履歴',
    empty: '商品の所有者がまだいません。先に「商品の所有者」で追加してください。',
    balanceHint: '未払金 = 現時点（全期間）で店舗が所有者にまだ支払うべき金額で、期間だけの値ではありません。',
    owners: '所有者を管理'
  },
  payout: {
    title: '{name} への支払い',
    balance: '未払金',
    amount: '金額',
    all: '残高全額',
    method: '支払方法',
    ref: '参照番号',
    refHint: '現金以外の方法では必須です（例: 振込番号）。',
    note: 'メモ',
    submit: '支払いを記録',
    saving: '保存中…',
    done: '支払い {doc} を記録しました。',
    historyTitle: '支払い履歴: {name}',
    docNo: '伝票番号',
    date: '日付',
    none: '支払いはまだありません。',
    more: 'さらに読み込む'
  }
};

export default consignment;
