export default {
  docTitle: '処方箋 | ACIRABA',
  title: '処方箋受信箱',
  subtitle: '医師が送信すると SIMRS から転送される処方箋。調剤または却下待ちです。',
  tabs: { menunggu: '待機中', diserahkan: '調剤済み', ditolak: '却下' },
  class: { rawat_inap: '入院', igd: '救急', rawat_jalan: '外来' },
  table: { patient: '患者', doctor: '医師', class: '区分', depot: '倉庫', drugs: '薬剤', time: '受信時刻', actions: '操作' },
  submit: '調剤する',
  reject: '却下する',
  confirmSubmit: '{patient} の処方箋を調剤しますか？ {bucket} の在庫が即座に減少します。',
  confirmReject: '{patient} の処方箋を却下しますか？ 在庫は変更されません。',
  rejectReasonLabel: '却下理由（任意）',
  submitDone: '{patient} の処方箋を調剤しました（{doc}）。',
  rejectDone: '{patient} の処方箋を却下しました。',
  empty: 'このキューに処方箋はありません。',
  loadFailed: '処方箋キューの読み込みに失敗しました:',
  live: 'ライブ',
  offline: '切断'
};
