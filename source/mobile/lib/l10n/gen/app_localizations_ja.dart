// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Japanese (`ja`).
class AppLocalizationsJa extends AppLocalizations {
  AppLocalizationsJa([String locale = 'ja']) : super(locale);

  @override
  String get appName => 'ARUS';

  @override
  String get loginTitleLine1 => 'レジアクセス';

  @override
  String get loginTitleLine2 => 'ARUS (Aciraba Upgrade System)';

  @override
  String get loginSubtitle => '続行するにはログインしてください';

  @override
  String get loginEmail => 'メールアドレス';

  @override
  String get loginEmailHint => 'you@company.com';

  @override
  String get loginPassword => 'パスワード';

  @override
  String get loginShowPassword => 'パスワードを表示';

  @override
  String get loginHidePassword => 'パスワードを隠す';

  @override
  String get loginRemember => 'ログイン状態を保持';

  @override
  String get loginSubmit => 'ログイン';

  @override
  String get loginEmailRequired => 'メールアドレスは必須です。';

  @override
  String get loginEmailInvalid => 'メールアドレスの形式が正しくありません。';

  @override
  String get loginPasswordRequired => 'パスワードは必須です。';

  @override
  String get loginServer => 'サーバー';

  @override
  String get logout => 'ログアウト';

  @override
  String homeWelcome(String name) {
    return 'ようこそ、$nameさん';
  }

  @override
  String get homeOutlet => 'アクティブな店舗';

  @override
  String get homeTenant => '事業';

  @override
  String get homeComingSoon => 'レジ画面を準備しています。';

  @override
  String get errorNetwork => 'サーバーに接続できません。';

  @override
  String get errorTimeout => 'サーバーが応答しません。もう一度お試しください。';

  @override
  String get errorUnknown => 'エラーが発生しました。もう一度お試しください。';

  @override
  String get errorInvalidCredentials => 'メールアドレスまたはパスワードが正しくありません。';

  @override
  String errorInvalidCredentialsLeft(int count) {
    return 'メールアドレスまたはパスワードが正しくありません。あと$count回失敗するとアカウントが一時的にロックされます。';
  }

  @override
  String get errorAccountDisabled => 'このアカウントは無効化されています。管理者に連絡してください。';

  @override
  String get errorNoOutlet => 'このアカウントにはアクティブな店舗がありません。管理者に連絡してください。';

  @override
  String errorAccountLocked(int minutes) {
    return '失敗回数が多すぎます。$minutes分後にもう一度お試しください。';
  }

  @override
  String get errorRateLimited => '試行回数が多すぎます。しばらくしてから再試行してください。';

  @override
  String get errorUnavailable => 'サービスが一時的に利用できません。後でもう一度お試しください。';

  @override
  String get errorInternal => 'サーバーでエラーが発生しました。';

  @override
  String get errorSessionInvalid => 'セッションが終了しました。もう一度ログインしてください。';

  @override
  String get themeSystem => 'システムに従う';

  @override
  String get themeLight => 'ライト';

  @override
  String get themeDark => 'ダーク';

  @override
  String get textSizeTooltip => '文字サイズ';

  @override
  String get textSizeTitle => '文字サイズ';

  @override
  String get textSizeSample => 'サンプルテキスト:ミルクコーヒー Rp 18.000';

  @override
  String get textSizeDecrease => '小さく';

  @override
  String get textSizeIncrease => '大きく';

  @override
  String get textSizeReset => 'リセット';

  @override
  String get textSizeDone => '完了';

  @override
  String themeTooltip(String mode) {
    return 'テーマ: $mode';
  }

  @override
  String get posTitle => 'レジ';

  @override
  String get posSearchHint => '名前、コード、バーコードで検索';

  @override
  String get posSearchEmpty => '商品が見つかりません。';

  @override
  String get posCartTitle => 'カート';

  @override
  String posItemsCount(int count) {
    return '$count 点';
  }

  @override
  String get posSubtotal => '小計';

  @override
  String get posDiscount => '値引き';

  @override
  String get posTaxLine => '消費税';

  @override
  String get posOtherCost => 'その他の費用';

  @override
  String get posTotal => '合計';

  @override
  String get posConfirm => '支払う';

  @override
  String get posViewCart => 'カートを見る';

  @override
  String get posPay => '支払い';

  @override
  String get posTaxToggle => '消費税を計算';

  @override
  String get posClearCart => 'カートを空にする';

  @override
  String get posClearCartAsk => 'カートを空にしますか？';

  @override
  String get posClearCartAskBody => 'カート内のすべての商品が削除され、元に戻せません。';

  @override
  String get posClearCartYes => 'はい、空にする';

  @override
  String get posClearCartNo => '戻る';

  @override
  String posInCart(String qty, String unit) {
    return '購入: $qty $unit';
  }

  @override
  String get posAddedToCart => '追加しました';

  @override
  String get posQtyAdd => 'カートに追加';

  @override
  String get posRemoveLine => '削除';

  @override
  String posStock(String qty) {
    return '在庫 $qty';
  }

  @override
  String posStockShort(String qty) {
    return '在庫不足（在庫 $qty）';
  }

  @override
  String get posBelowCost => '原価を下回る価格';

  @override
  String get posQuoteFailed => '合計を計算できませんでした。';

  @override
  String get posPanelOutlet => '店舗';

  @override
  String get posPanelCashier => 'キャッシャー';

  @override
  String get posPanelBusiness => '事業';

  @override
  String get posPanelShift => 'シフト';

  @override
  String get posPanelToggle => '店舗情報';

  @override
  String get posBackHome => 'ホームに戻る';

  @override
  String posShiftOpenedAt(String time) {
    return '$time に開始';
  }

  @override
  String get posShiftNone => 'まだシフトがありません';

  @override
  String get shiftOpenTitle => 'シフトを開く';

  @override
  String get shiftOpenHint => '販売を始める前に、レジ引き出しの開始現金を入力してください。';

  @override
  String get shiftOpeningCash => '開始現金 (円)';

  @override
  String get shiftOpenSubmit => 'シフトを開く';

  @override
  String get payTitle => '支払い';

  @override
  String get payMethod => '方法';

  @override
  String get payAmount => '金額 (円)';

  @override
  String get payExact => 'ちょうどの金額';

  @override
  String get payAddMethod => '方法を追加';

  @override
  String get payRef => '参照番号';

  @override
  String get payEraGenerate => 'QRISコードを作成';

  @override
  String get payEraPartner => 'Partner Payment';

  @override
  String get payEraPartnerOpen => '支払いページを開く';

  @override
  String get payEraRegenerate => 'QRを再作成';

  @override
  String get payEraCreating => 'QRを作成中…';

  @override
  String get qrShare => '共有';

  @override
  String get qrZoomHint => 'ピンチで拡大';

  @override
  String payEraScan(String amount) {
    return 'お客様に $amount のスキャンと支払いをお願いしてください';
  }

  @override
  String get payEraBreakTotal => '取引合計';

  @override
  String get payEraBreakCode => '固有コード';

  @override
  String get payEraBreakPay => 'お支払い合計';

  @override
  String payEraCodeNote(String base) {
    return '固有コードは店舗の口座に入ります。伝票は $base のままです。';
  }

  @override
  String get payEraWaiting => '支払い待ち…お支払い完了後にノートが自動保存されます。';

  @override
  String get payEraPaid => 'QRIS支払いを受け付けました';

  @override
  String get payEraFailed => 'QRIS支払いが失敗しました。新しいQRを作成してください。';

  @override
  String get payEraExpired => 'QRの有効期限が切れました。新しいQRを作成してください。';

  @override
  String get payEraCancelled => '支払いがキャンセルされました。新しいQRを作成してください。';

  @override
  String get payEraNeedPaid => 'QRを作成し、支払い完了を待ってください。';

  @override
  String get payEraForceShow => 'EraPayが応答しない場合は強制保存';

  @override
  String get payEraForceHint =>
      '強制保存: 伝票は保存され「EraPayでの確認が必要」とマークされ、自動的に照合されます。未払いの場合は取消しされ、在庫が戻ります。オーナー/スーパーバイザーの承認が必要です。';

  @override
  String get payEraPendingTitle => 'QRIS支払いがまだ未確認です';

  @override
  String get payEraPendingNotice =>
      '伝票は「EraPayでの確認が必要」とマークされ、自動的に照合されます。未払いの場合は自動的に取消しされ、在庫が戻ります。';

  @override
  String get errorEraDisabled => 'EraPay統合がサーバーで有効になっていません。';

  @override
  String get errorEraNotConfigured =>
      'この店舗にEraPay APIキーが設定されていません。オーナーに支払い方法（Web）で設定してもらってください。';

  @override
  String get errorEraRejected => 'EraPayがこのQRIS請求を拒否しました。';

  @override
  String get errorEraUnavailable => 'EraPayに接続できません。もう一度お試しください。';

  @override
  String get errorEraNotPaid => 'QRIS支払いが未完了、金額不一致、または他のノートに使用済みです。';

  @override
  String get payTotalDue => '請求合計';

  @override
  String get payPaid => '支払い済み';

  @override
  String get payChange => 'お釣り';

  @override
  String payShortBy(String amount) {
    return '$amount 不足';
  }

  @override
  String get payItemsTitle => '購入する商品';

  @override
  String get paySubmit => '支払いを実行する';

  @override
  String get payProcessing => '処理中…';

  @override
  String get paySuccessTitle => '取引が完了しました';

  @override
  String paySuccessDoc(String docNo) {
    return 'ノート番号 $docNo';
  }

  @override
  String get payNewSale => '新しい取引';

  @override
  String payChangeDue(String amount) {
    return 'お釣り $amount';
  }

  @override
  String get errorShiftRequired => '販売前にシフトを開いてください。';

  @override
  String get errorStockInsufficient => 'いずれかの商品の在庫が不足しています。';

  @override
  String get errorValidation => '入力内容が不正です。確認してください。';

  @override
  String get errorForbidden => 'この操作を行う権限がありません。';

  @override
  String get errorIdempotencyMismatch => 'リクエストが前回の取引と競合しています。もう一度お試しください。';

  @override
  String get errorMethodInactive => 'この支払い方法は無効です。';

  @override
  String get errorEditWindow => '編集可能な期間を超えています。';

  @override
  String get serverTitle => 'サーバーアドレス';

  @override
  String get serverHelp =>
      'ARUSサーバーを選択します。実機スマホでテストするには、同じネットワークのPCのIPアドレスを入力します（例: http://192.168.1.10:8080）。';

  @override
  String get serverLabel => 'サーバーアドレス';

  @override
  String get serverInvalid => 'http:// または https:// で始まり、アドレスが含まれている必要があります。';

  @override
  String get save => '保存';

  @override
  String get posCartEmptyTitle => 'カートは空です';

  @override
  String get posCartEmptyHint => '商品を選んで販売を始めましょう';

  @override
  String get languageTooltip => '言語';

  @override
  String get languageSystem => '端末に従う';

  @override
  String get outletSwitch => '店舗切り替え';

  @override
  String get outletSwitchTitle => '店舗を選択';

  @override
  String outletSwitched(String name) {
    return '現在 $name の店舗です';
  }

  @override
  String get outletApprovalTitle => '店舗切り替えの承認';

  @override
  String outletApprovalBody(String name) {
    return 'レジから $name への切り替えにはオーナー/スーパーバイザーの承認が必要です。現在のカートは空になります。';
  }

  @override
  String get outletApprovalNone => '移動先の店舗に承認者がいません。';

  @override
  String get outletApprover => '承認者';

  @override
  String get outletPin => '承認者PIN（6桁）';

  @override
  String get outletApprovalConfirm => '承認して切り替え';

  @override
  String get errorPinRequired => 'オーナー/スーパーバイザーの承認（PIN）が必要です。';

  @override
  String get errorInvalidPin => '承認者またはPINが正しくありません。';

  @override
  String get errorPinLocked => '試行回数が多すぎたためPINが一時的にロックされています。後でもう一度お試しください。';

  @override
  String get posShiftCloseTooltip => 'シフトを閉じる';

  @override
  String get posSalesTodayTooltip => '売上';

  @override
  String shiftCloseTitle(String doc) {
    return 'シフト $doc を閉じる';
  }

  @override
  String get shiftCloseBody =>
      '各方法の引き出しにある現金を数えて下に入力してください。差額にはメモとオーナー/スーパーバイザーの承認が必要です。';

  @override
  String shiftCloseOpened(String time) {
    return '$time に開始';
  }

  @override
  String shiftCloseSales(String count, String total) {
    return '$count ノート、$total';
  }

  @override
  String shiftCloseVoid(String count) {
    return '$count 件のキャンセル';
  }

  @override
  String shiftCloseReceivable(String amount) {
    return '売掛金 $amount';
  }

  @override
  String get shiftColExpected => '期待値';

  @override
  String get shiftColCounted => '現金（円）';

  @override
  String get shiftColDiff => '差額';

  @override
  String get shiftFillExpected => '期待値で埋める';

  @override
  String get shiftTotalDiff => '差額合計';

  @override
  String get shiftNote => '差額メモ';

  @override
  String get shiftNoteHint => '差額の原因を説明（3文字以上）';

  @override
  String get shiftNeedApproval => '差額があります:オーナー/スーパーバイザーの承認が必要です。';

  @override
  String get shiftApprovalNone => 'この店舗に承認者がいません。';

  @override
  String get shiftCloseSubmit => 'シフトを閉じる';

  @override
  String get shiftChangedNotice =>
      'サマリー表示後に新しい取引がありました。サマリーは再読み込み済みです。数え直してください。';

  @override
  String shiftClosedTitle(String doc) {
    return 'シフト $doc を閉じました';
  }

  @override
  String get shiftClosedBody => 'サマリーは固定され、サーバーに保存されました。';

  @override
  String get shiftTotalExpected => '期待値';

  @override
  String get shiftTotalCounted => '数えた額';

  @override
  String get shiftOpenNew => '新しいシフトを開く';

  @override
  String get shiftDone => '完了';

  @override
  String get errorShiftRecapChanged =>
      'サマリー表示後に新しい取引がありました。サマリーを再読み込みしてから数え直してください。';

  @override
  String get errorShiftDiffNote => '差額にはメモと承認が必要です。';

  @override
  String get errorShiftClosed => 'このシフトはすでに閉じています。';

  @override
  String get errorShiftAlreadyOpen => 'この店舗のシフトはすでに開いています。';

  @override
  String get salesTodayTitle => '現在のシフトの売上';

  @override
  String salesTodaySummary(String count, String total) {
    return '$count ノート、$total';
  }

  @override
  String get salesTodaySearch => 'ノート番号を検索';

  @override
  String get salesTodayEmpty => 'まだ売上がありません。';

  @override
  String get salesTodayTruncated => 'リストが切り詰められました。検索で絞り込んでください。';

  @override
  String get saleVoidAction => '伝票をキャンセル';

  @override
  String saleVoidTitle(String docNo) {
    return '伝票 $docNo をキャンセルしますか？';
  }

  @override
  String get saleVoidReasonLabel => 'キャンセル理由（3文字以上）';

  @override
  String get saleVoidConfirm => '伝票をキャンセル';

  @override
  String get locTitle => '店舗の位置情報';

  @override
  String get locBody =>
      'ARUSはこの端末のGPSで、使用中の店舗の位置を更新します。位置情報はアプリ起動時と店舗選択時のみ取得し、位置情報の許可が必要です。';

  @override
  String get locAllow => '位置情報を許可';

  @override
  String get locDenied => '位置情報が拒否されています。設定でARUSの位置情報を許可してください。';

  @override
  String get locServiceOff => '端末のGPSがオフです。店舗の位置を更新するには位置情報をオンにしてください。';

  @override
  String get locOpenSettings => '設定を開く';

  @override
  String get saleVoidBadge => 'キャンセル';

  @override
  String saleReturnedBadge(String amount) {
    return '返品 $amount';
  }

  @override
  String get saleCreditBadge => '売掛';

  @override
  String saleDetailCashier(String name) {
    return 'キャッシャー $name';
  }

  @override
  String saleDetailMember(String name) {
    return 'メンバー $name';
  }

  @override
  String saleVoidReason(String reason) {
    return 'キャンセル理由: $reason';
  }

  @override
  String get saleSubtotal => '小計';

  @override
  String get saleDiscount => '値引き';

  @override
  String get saleTax => '消費税';

  @override
  String get saleOtherCost => 'その他の費用';

  @override
  String get saleTotal => '合計';

  @override
  String get salePaid => '支払い済み';

  @override
  String get saleChange => 'お釣り';

  @override
  String get saleReceivable => '売掛金';

  @override
  String get posScanTooltip => 'カメラでバーコードをスキャン';

  @override
  String get scanTitle => '商品をスキャン';

  @override
  String get scanTorch => 'ライト';

  @override
  String get scanSwitchCamera => 'カメラ切り替え';

  @override
  String get scanHint => 'カメラを商品のバーコードに向けてください';

  @override
  String get scanDone => '完了';

  @override
  String get scanPermissionDenied =>
      'カメラの権限が拒否されました。スマホの設定でARUSにカメラの使用を許可してください。';

  @override
  String get scanCameraError => 'カメラを開けませんでした。';

  @override
  String scanAdded(String name) {
    return '$name をカートに追加しました';
  }

  @override
  String scanNotFound(String code) {
    return 'コード $code は見つかりません';
  }

  @override
  String scanAmbiguous(String code) {
    return 'コード $code が複数の商品と一致します。手動で検索してください';
  }

  @override
  String get memberChoose => 'メンバーを選択';

  @override
  String get memberChange => 'メンバーを変更';

  @override
  String get memberGeneral => '一般のお客様';

  @override
  String get memberSearchHint => '名前、コード、電話番号で検索';

  @override
  String get memberSearchEmpty => 'メンバーが見つかりません。';

  @override
  String get memberRemove => 'メンバーを外す';

  @override
  String memberPoints(int points) {
    return '$points ポイント';
  }

  @override
  String memberPointsAndDeposit(int points, String deposit) {
    return '$points ポイント・デポジット $deposit';
  }

  @override
  String memberEarn(int points) {
    return '+$points ポイント';
  }

  @override
  String get memberRedeemTitle => 'ポイント交換';

  @override
  String memberRedeemAvailable(int points, String value) {
    return '最大 $points ポイント交換できます（価値 $value）';
  }

  @override
  String get memberRedeemField => '交換するポイント';

  @override
  String get memberRedeemAll => 'すべて';

  @override
  String get memberRedeemNone => 'このメンバーのポイントはこのノートでまだ交換できません。';

  @override
  String get memberRedeemReset => '交換をキャンセル';

  @override
  String get memberRedeemDone => '適用';

  @override
  String memberRedeemValue(String amount) {
    return '値引き $amount';
  }

  @override
  String get errorRedeemInvalid => '交換ポイントが上限を超えています。数を減らしてください。';

  @override
  String payDepositOver(String amount) {
    return 'デポジットが残高を超えています（$amount）';
  }

  @override
  String get adjustTitle => '価格/値引きの変更';

  @override
  String get adjustBody => '承認者（オーナー/スーパーバイザー）のPINによる承認が必要です。';

  @override
  String get adjustItem => '商品';

  @override
  String get adjustListPrice => '通常価格';

  @override
  String get adjustTabPrice => '価格変更';

  @override
  String get adjustTabDiscount => '値引き';

  @override
  String get adjustNewPrice => '新しい単価 (円)';

  @override
  String get adjustDiscountRp => '値引き (円)';

  @override
  String get adjustDiscountPct => '値引き (%)';

  @override
  String get adjustUnitTotal => '行の合計';

  @override
  String get adjustUnitPerUnit => '単価あたり';

  @override
  String adjustPercentPreview(String amount) {
    return '単価あたりの値引き $amount';
  }

  @override
  String get adjustChecking => 'PINを確認中…';

  @override
  String get adjustApply => '適用';

  @override
  String get adjustReset => '通常価格に戻す';

  @override
  String get adjustEditTooltip => '価格/値引きの変更';

  @override
  String get adjustBadgePrice => '価格変更';

  @override
  String adjustBadgeDiscount(String amount) {
    return '値引き $amount';
  }

  @override
  String adjustApprovedBy(String name) {
    return '$name が承認';
  }

  @override
  String get paySurcharge => '支払い方法の手数料';

  @override
  String get payCharged => 'お客様に請求';

  @override
  String payFeeCustomer(String rate, String fee, String amount) {
    return '手数料 $rate = $fee、お客様に請求されます（お客様は $amount 支払います）';
  }

  @override
  String payFeeStore(String rate, String fee) {
    return '手数料 $rate = $fee、店舗負担';
  }

  @override
  String paySurchargeDone(String surcharge, String charged) {
    return '方法手数料 $surcharge・請求 $charged';
  }

  @override
  String get costsTitle => 'メモとその他の費用';

  @override
  String get costsHint => '明細付きのその他の費用（最大20）、例:送料や梱包費。';

  @override
  String get costsName => '費用名';

  @override
  String get costsAmount => '金額 (円)';

  @override
  String get costsRemove => '削除';

  @override
  String get costsAdd => '費用を追加';

  @override
  String get costsTotal => 'その他の費用合計';

  @override
  String get costsDone => '適用';

  @override
  String get costsClear => 'すべて削除';

  @override
  String get posCostsButton => 'メモとその他の費用';

  @override
  String posTaxStore(String pct) {
    return '店舗税 ($pct%)';
  }

  @override
  String posTaxGov(String pct) {
    return '政府税 ($pct%)';
  }

  @override
  String get posCostUnnamed => 'その他の費用';

  @override
  String get payModePay => '支払い';

  @override
  String get payModeCredit => '掛け売り';

  @override
  String get payCreditNoMember => '掛け売りはメンバー限定です。先にカートでメンバーを選択してください。';

  @override
  String get payCreditNotNeeded => '頭金が合計を支払っています。「支払い」モードを使用してください。';

  @override
  String get payCreditDpAdd => '頭金（DP）を追加';

  @override
  String get payCreditReceivable => '売掛金（未払残高）';

  @override
  String get payCreditDue => '支払期日';

  @override
  String payCreditDueDays(int days) {
    return 'ノートから $days 日';
  }

  @override
  String get payCreditNoDue => '期日なし';

  @override
  String get payCreditLimit => '与信限度';

  @override
  String get payCreditNoLimit => '無制限';

  @override
  String get payCreditOutstanding => '現在の売掛金';

  @override
  String get payCreditAfter => 'このノート後の売掛金';

  @override
  String get payCreditOverLimit => 'メンバーの与信限度を超えています。承認者とそのPINが必要です。';

  @override
  String get payCreditSameApprover => '認証者（価格/値引き変更）と同じ与信限度承認者を使用します。';

  @override
  String get errorCreditLimit => 'メンバーの売掛金が与信限度を超えています。承認者（PIN）の承認が必要です。';

  @override
  String paySuccessReceivable(String amount) {
    return '売掛金 $amount';
  }

  @override
  String paySuccessDue(String date) {
    return '支払期日 $date';
  }

  @override
  String get pendingHoldTitle => 'ノートを保留';

  @override
  String get pendingLabel => 'ラベル（任意）';

  @override
  String get pendingLabelHint => 'お客様名または特徴';

  @override
  String get pendingHold => '保留';

  @override
  String get pendingHoldTooltip => 'ノートを保留';

  @override
  String get pendingListTooltip => '待機中の取引';

  @override
  String pendingFull(int max) {
    return '保留リストがいっぱいです（最大 $max）。先に1つ開くか削除してください。';
  }

  @override
  String pendingSaved(int no) {
    return 'ノートを Pending $no として保留しました';
  }

  @override
  String pendingOpened(int no) {
    return 'Pending $no を開きました';
  }

  @override
  String pendingOpenedSwapped(int no, int saved) {
    return 'Pending $no を開きました;以前の内容は Pending $saved として保存されました';
  }

  @override
  String pendingTitle(int count, int max) {
    return '待機中の取引（$count/$max）';
  }

  @override
  String get pendingHint => 'このスマホに保存され、24時間で期限切れになります。開くと価格と在庫が再計算されます。';

  @override
  String get pendingEmpty => '保留中のノートがありません。';

  @override
  String pendingNo(int no) {
    return 'Pending $no';
  }

  @override
  String pendingLines(int count) {
    return '$count 行';
  }

  @override
  String get pendingDelete => '削除';

  @override
  String pendingDeleteAsk(int no) {
    return 'Pending $no を削除しますか？';
  }

  @override
  String get payEraWaitBg => '入金を待って次の客へ';

  @override
  String get payEraWaitBgHint =>
      'カートとこのQRは保留伝票に保管されます。レジ画面を開いている間は入金が自動で確認され、完了時に音が鳴ります。待機の目安は10分です。';

  @override
  String pendingEraParked(int no) {
    return '保留 $no: QRIS入金待ちです。次のお客様に進めます。';
  }

  @override
  String pendingEraWaiting(String amount) {
    return '$amount の入金待ち';
  }

  @override
  String pendingEraLeft(String time) {
    return '残り $time';
  }

  @override
  String get pendingEraOver => '10分超過';

  @override
  String get pendingEraPaid => '入金済み: この伝票を開くと自動で保存されます';

  @override
  String get pendingEraDead => 'QR失敗/期限切れ: 開いて新しいQRを作成してください';

  @override
  String pendingEraPaidToast(String name, String amount) {
    return '$name 入金済み: $amount。保留伝票から開いて保存してください。';
  }

  @override
  String get pendingEraCheck => '入金確認';

  @override
  String get pendingEraCheckFailed => 'サーバーに接続できません。もう一度確認してください。';

  @override
  String pendingEraNotYet(String label) {
    return '$label: まだ入金がありません。';
  }

  @override
  String get pendingEraLimit =>
      'QRIS入金の待機目安はQR作成から10分です。保留伝票は自動削除されません。超過して未入金なら手動で削除してください。';

  @override
  String pendingEraDeleteAsk(int no) {
    return '保留 $no にはQRIS請求が残っています。お客様が支払い済みの場合、伝票なしで入金されます。削除しますか?';
  }

  @override
  String get shortcutsEmpty => 'まだショートカットがありません。右のアイコンをタップして設定してください。';

  @override
  String get shortcutsManage => '商品ショートカットを管理';

  @override
  String get shortcutsTitle => '商品ショートカット';

  @override
  String get shortcutsHint => 'あなたの16スロット（Webレジと同じ）です。スロットをタップして商品を割り当ててください。';

  @override
  String get shortcutsSlotEmpty => '空 — タップして商品を割り当て';

  @override
  String get shortcutsInactive => '無効な商品';

  @override
  String get shortcutsClear => 'スロットを空にする';

  @override
  String get salespersonLabel => '営業担当';

  @override
  String get salespersonNone => '一般（営業担当なし）';

  @override
  String get salespersonSearch => '営業担当を検索';

  @override
  String get salespersonEmpty => '営業担当が見つかりません。';

  @override
  String get payQuickAmounts => '受け取った現金';

  @override
  String get categoryAll => 'すべて';

  @override
  String get noteLabel => 'ノートのメモ';

  @override
  String get noteHint => '例:お客様名、預かり、配送先住所';

  @override
  String homeGreetMorning(String name) {
    return 'おはようございます、$nameさん';
  }

  @override
  String homeGreetNoon(String name) {
    return 'こんにちは、$nameさん';
  }

  @override
  String homeGreetAfternoon(String name) {
    return 'こんばんは、$nameさん';
  }

  @override
  String homeGreetNight(String name) {
    return 'おやすみなさい、$nameさん';
  }

  @override
  String get homeTodayTitle => '本日の売上';

  @override
  String get homeTodayNotes => 'ノート';

  @override
  String get homeShiftLabel => 'シフト';

  @override
  String get homeStallHint => 'タップして販売を開始';

  @override
  String get errorNoCashMethod => '現金支払い方法が利用できません。';

  @override
  String get updateTitle => 'アップデートがあります';

  @override
  String updateVersions(String current, String latest) {
    return 'インストール済み $current → 新バージョン $latest';
  }

  @override
  String get updateBody => 'ARUSを最新バージョンに更新して続行してください。';

  @override
  String get updateNow => '今すぐ更新';

  @override
  String get updCheckTitle => 'アップデートを確認';

  @override
  String get updChecking => 'アップデートを確認中…';

  @override
  String get updUpToDate => '最新バージョンです';

  @override
  String get updUpToDateBody => 'ARUS は最新バージョンです。';

  @override
  String get updFailedTitle => '確認できませんでした';

  @override
  String get updPlayUnavailable => 'Google Play に接続できません。接続を確認して再試行してください。';

  @override
  String get updPlayBody =>
      'ARUS の新しいバージョンが Google Play にあります。修正と新機能のために更新してください。';

  @override
  String get updForcedBody => 'ARUS を引き続き使うには、このアップデートが必要です。';

  @override
  String get updLater => 'あとで';

  @override
  String get updReadyTitle => 'インストールの準備ができました';

  @override
  String get updReadyBody => 'アップデートをダウンロードしました。アプリを再起動してインストールします。';

  @override
  String get updRestart => '再起動してインストール';

  @override
  String get updAvailableBadge => '新しいバージョンがあります';

  @override
  String get updateRetry => '再試行';

  @override
  String get updateDownloading => 'アップデートをダウンロード中…';

  @override
  String get updateInstalling => 'インストーラーを開いています…';

  @override
  String get updatePermission =>
      '開いた画面でARUSにアプリのインストールを許可し、ここに戻って「今すぐ更新」をタップしてください。';

  @override
  String get updateFailed => 'アップデートをダウンロードできませんでした。接続を確認して再試行してください。';

  @override
  String appVersion(String version) {
    return 'バージョン $version';
  }

  @override
  String get serverPresetProd => '本番';

  @override
  String get serverPresetEmulator => 'エミュレーター';

  @override
  String get serverPresetCustom => 'または他のアドレスを入力:';

  @override
  String get posPanelVersion => 'アプリバージョン';

  @override
  String get printerMenu => 'レシートプリンター';

  @override
  String get printerTitle => 'レシートプリンター（Bluetooth）';

  @override
  String get printerHint =>
      '先にAndroid設定>Bluetoothでプリンターをペアリングし、ここで選択してください。この設定はこのスマホだけに適用されます。';

  @override
  String get printerRefresh => 'リストを再読み込み';

  @override
  String get printerNonePaired =>
      'ペアリング済みのBluetoothデバイスがまだありません。Android設定でプリンターをペアリングしてから再読み込みしてください。';

  @override
  String get printerRename => '表示名を変更';

  @override
  String get printerPaper => '用紙幅';

  @override
  String get printerPaper58 => '58 mm';

  @override
  String get printerPaper80 => '80 mm';

  @override
  String get printerCut => '用紙を自動カット';

  @override
  String get printerAuto => '支払い後にレシートを自動印刷';

  @override
  String get voiceKinds => '金額を読み上げる支払方法';

  @override
  String get printerTest => 'プリンターをテスト';

  @override
  String get printerTestSent => 'テストページを送信しました。';

  @override
  String get printerNotConfigured =>
      'プリンターが選択されていません。先にBluetoothプリンターを選択してください。';

  @override
  String get printerPermissionDenied =>
      'Bluetoothの権限が拒否されました。アプリ設定でARUSにBluetoothの使用を許可してください。';

  @override
  String get printerBluetoothOff => 'Bluetoothがオフです。オンにしてから再試行してください。';

  @override
  String get printerConnectFailed =>
      'プリンターに接続できません。プリンターの電源が入っていて、スマホの近くにあることを確認してください。';

  @override
  String get printerWriteFailed => 'プリンターへのデータ送信に失敗しました。プリンターを確認してから再試行してください。';

  @override
  String get printReceipt => 'レシートを印刷';

  @override
  String get printReprint => '再印刷';

  @override
  String get printPrinting => '印刷中…';

  @override
  String printFailed(String error) {
    return 'レシート印刷に失敗しました: $error';
  }

  @override
  String get receiptNo => '番号';

  @override
  String get receiptDate => '日付';

  @override
  String get receiptCashier => 'キャッシャー';

  @override
  String get receiptMember => 'メンバー';

  @override
  String get receiptSalesperson => '営業';

  @override
  String receiptCopy(int n) {
    return '*** $n 枚目のコピー ***';
  }

  @override
  String get receiptVoid => '*** キャンセル済み ***';

  @override
  String get receiptSuperseded => '*** 改訂で差し替え ***';

  @override
  String get receiptEraPending => '*** EraPayの確認が必要 ***';

  @override
  String get receiptLineDiscount => '値引き';

  @override
  String get receiptSubtotal => '小計';

  @override
  String get receiptDiscount => '割引';

  @override
  String receiptVoucher(String code) {
    return 'クーポン $code';
  }

  @override
  String receiptRedeem(int points) {
    return '$points ポイント交換';
  }

  @override
  String receiptTaxStore(String pct) {
    return '店舗税 $pct%';
  }

  @override
  String receiptTaxGov(String pct) {
    return '税 $pct%';
  }

  @override
  String get receiptOtherCost => 'その他の費用';

  @override
  String get receiptTotal => '合計';

  @override
  String get receiptSurcharge => '支払い手数料';

  @override
  String get receiptCharged => '請求合計';

  @override
  String get receiptReceivable => '売掛';

  @override
  String get receiptDue => '支払期日';

  @override
  String get receiptChange => 'お釣り';

  @override
  String get receiptSaved => 'お得額';

  @override
  String get receiptPointsEarned => '獲得ポイント';

  @override
  String get receiptTestTitle => 'プリンターのテストページ';

  @override
  String get salesFrom => '開始';

  @override
  String get salesTo => '終了';

  @override
  String get salesPresetToday => '今日';

  @override
  String get salesRangeInvalid => '終了時刻は開始時刻より後にしてください。';

  @override
  String get salesRangeTooLong => '期間は最大62日です。';

  @override
  String get salesPrintRecap => '集計を印刷';

  @override
  String get salesMethodsTitle => '支払方法別レポート';

  @override
  String salesMethodNotes(String count) {
    return '$count 件';
  }

  @override
  String get salesDrawerTitle => '手元にあるべき金額（現物確認）';

  @override
  String get salesFlowsTitle => 'このレジ経由のその他の入出金';

  @override
  String salesReturnsRow(String count) {
    return '返品 ($count)';
  }

  @override
  String get salesNetTotal => '返品後の純売上';

  @override
  String get salesCreditRow => '売掛';

  @override
  String get salesSurchargeRow => '決済手数料（顧客負担）';

  @override
  String get flowReceivablePayment => '売掛金の入金';

  @override
  String get flowDepositTopup => 'デポジット入金';

  @override
  String get flowDepositWithdraw => 'デポジット引出';

  @override
  String get flowSaleReturn => '販売返品の返金';

  @override
  String get flowPayablePayment => '仕入先への支払';

  @override
  String get flowPurchaseReturn => '仕入返品の返金';

  @override
  String get flowSupplierCashout => '仕入先クレジット払出';

  @override
  String get flowReservationDeposit => '予約の前受金（受領）';

  @override
  String get flowReservationRefund => '予約の前受金（返金）';

  @override
  String get recapTitle => '売上集計';

  @override
  String get recapCashier => 'レジ担当';

  @override
  String get recapPeriod => '期間';

  @override
  String get recapCount => '伝票数';

  @override
  String get recapVoided => '取消伝票';

  @override
  String get recapRevenue => '売上高';

  @override
  String get recapByMethod => '支払方法別売上';

  @override
  String get itemAddTooltip => '商品を追加';

  @override
  String get itemAddTitle => '新しい商品を追加';

  @override
  String get itemName => '商品名';

  @override
  String get itemSellPrice => '販売価格';

  @override
  String get itemCost => '仕入原価';

  @override
  String get itemUnit => '単位';

  @override
  String get itemCategory => 'カテゴリ（任意）';

  @override
  String get itemCategoryNone => 'カテゴリなし';

  @override
  String get itemAddUnit => '単位を追加';

  @override
  String get itemAddCategory => 'カテゴリを追加';

  @override
  String get itemMasterName => '名前';

  @override
  String get itemBarcode => 'バーコード（任意）';

  @override
  String get itemKind => '種類';

  @override
  String get itemKindGoods => '商品';

  @override
  String get itemKindService => 'サービス';

  @override
  String get itemInitialStock => '開始在庫（任意）';

  @override
  String get itemAllowNegative => 'マイナス在庫を許可';

  @override
  String get itemAllowNegativeHint => '在庫未入力でも販売できます。仕入を登録するまで在庫はマイナスになります。';

  @override
  String get itemStockHint => '開始在庫もマイナス在庫もない場合、在庫を追加するまで販売できません。';

  @override
  String get itemServiceHint => 'サービスは在庫を使いません。';

  @override
  String itemSaved(String name) {
    return '$name を追加しました';
  }

  @override
  String get itemRequired => '必須項目です';

  @override
  String get itemInvalidNumber => '数値が正しくありません';

  @override
  String get itemNoUnits => '単位がありません。先にWebで単位を追加してください。';

  @override
  String get itemScanBarcode => 'バーコードをスキャン';

  @override
  String get itemScanned => 'バーコードを読み取りました';

  @override
  String get itemLoadFailed => '単位/カテゴリを読み込めませんでした。';

  @override
  String get reportToday => '今日';

  @override
  String get report7Days => '7日間';

  @override
  String get reportThisMonth => '今月';

  @override
  String get reportLastMonth => '先月';

  @override
  String get reportCustom => '日付を選択';

  @override
  String get reportAllOutlets => '全店舗';

  @override
  String get reportEmpty => 'この期間の売上はありません。';

  @override
  String get menuItems => '商品';

  @override
  String get menuSales => 'レポート';

  @override
  String get reportItems => '商品レポート';

  @override
  String get reportSales => '売上レポート';

  @override
  String get reportPerInvoice => '伝票別売上';

  @override
  String get reportTopItems => '売れ筋商品';

  @override
  String get reportSalesDetail => '売上明細';

  @override
  String get reportByDate => '日別';

  @override
  String get reportInvoiceDetail => '伝票明細';

  @override
  String get reportCashiers => 'レジ担当別';

  @override
  String get reportCustomers => '顧客別売上';

  @override
  String get reportCustomerInvoices => '顧客別伝票';

  @override
  String get reportExpected => 'あるべき額';

  @override
  String get reportCounted => '実査額';

  @override
  String get reportDiff => '差額';

  @override
  String reportInvoiceCount(String count) {
    return '$count 件';
  }

  @override
  String get reportComingSoon => '近日公開。';

  @override
  String get reportLoadMore => 'さらに読み込む';

  @override
  String get menuAll => 'すべてのメニュー';

  @override
  String get menuPurchases => '仕入';

  @override
  String get itemsTitle => '商品';

  @override
  String get itemsSearch => '名前・コード・バーコードで検索';

  @override
  String get itemsEmpty => '商品がありません。';

  @override
  String get itemsTabActive => '有効';

  @override
  String get itemsTabArchived => 'アーカイブ';

  @override
  String get itemsEdit => '商品を編集';

  @override
  String get itemsArchive => 'アーカイブ';

  @override
  String get itemsRestore => '再有効化';

  @override
  String itemsArchiveAsk(String name) {
    return '$name をアーカイブしますか？レジには表示されなくなりますが、取引履歴は保持されます。';
  }

  @override
  String itemsArchived(String name) {
    return '$name をアーカイブしました';
  }

  @override
  String itemsRestored(String name) {
    return '$name を再有効化しました';
  }

  @override
  String itemsUpdated(String name) {
    return '$name を更新しました';
  }

  @override
  String itemsStock(String qty) {
    return '在庫 $qty';
  }

  @override
  String get itemsEditTitle => '商品を編集';

  @override
  String get itemsCostNote => '原価は仕入で更新されます。ここでは変更できません。';

  @override
  String get itemsArchivedHint => 'アーカイブは最大30件まで表示します。検索で絞り込んでください。';

  @override
  String get commonCancel => 'キャンセル';

  @override
  String get commonSave => '保存';

  @override
  String get commonRetry => '再試行';

  @override
  String get purTitle => '仕入';

  @override
  String get purAdd => '新規仕入';

  @override
  String get purCashNote => 'スマホからの仕入は常に現金払いで、すぐに在庫が増えます。';

  @override
  String get purSupplier => '仕入先';

  @override
  String get purPickSupplier => '仕入先を選択';

  @override
  String get purSearchSupplier => '仕入先を検索';

  @override
  String get purNoSupplier => '仕入先が見つかりません。';

  @override
  String get purAddSupplier => '仕入先を追加';

  @override
  String get purSupplierName => '仕入先名';

  @override
  String get purDate => '日付';

  @override
  String get purInvoiceNo => '仕入先伝票番号（任意）';

  @override
  String get purNote => 'メモ（任意）';

  @override
  String get purLines => '仕入商品';

  @override
  String get purAddItem => '商品を追加';

  @override
  String get purSearchItem => '商品を検索';

  @override
  String get purQty => '数量';

  @override
  String get purPrice => '仕入単価';

  @override
  String get purSubtotal => '小計';

  @override
  String get purTax => '税';

  @override
  String get purOtherCost => 'その他費用';

  @override
  String get purTotal => '現金合計';

  @override
  String get purSave => '仕入を保存';

  @override
  String purSaved(String doc) {
    return '仕入 $doc を保存しました。在庫が増えました';
  }

  @override
  String get purNoLines => '商品を1つ以上追加してください。';

  @override
  String get purNeedSupplier => '先に仕入先を選択してください。';

  @override
  String get purBadLine => '数量は0より大きく、単価は必須です。';

  @override
  String get purEmpty => 'この期間の仕入はありません。';

  @override
  String purSummary(String count, String total) {
    return '$count 件、$total';
  }

  @override
  String get purRange30 => '30日間';

  @override
  String get purDetailTitle => '仕入の詳細';

  @override
  String get purEdit => '編集';

  @override
  String get purEditTitle => '仕入を編集';

  @override
  String get purVoid => '取消';

  @override
  String purVoidAsk(String doc) {
    return '仕入 $doc を取り消しますか？在庫が再び減ります。';
  }

  @override
  String get purReason => '理由（3文字以上）';

  @override
  String get purVoided => '仕入を取り消しました';

  @override
  String get purEdited => '仕入を更新しました';

  @override
  String get purStatusVoid => '取消';

  @override
  String get purStatusRevised => '改訂済み';

  @override
  String purVoidReason(String reason) {
    return '取消理由: $reason';
  }

  @override
  String purBy(String name) {
    return '記録者: $name';
  }

  @override
  String get errorPurchaseNotEditable => 'この仕入はこれ以上変更できません（取消済みまたは改訂済み）。';

  @override
  String get errorPurchaseHasReturns => 'この仕入には返品があります。先に返品を取り消してください。';

  @override
  String get errorItemUnavailable => 'この商品は仕入できません。';

  @override
  String get errorCodeTaken => '商品コードは既に使われています。';

  @override
  String get errorEditWindowClosed => '編集可能な期間が過ぎました。';

  @override
  String get errorPlanTxLimit => 'プランの1日の取引上限に達しました。サブスクリプションからアップグレードしてください。';

  @override
  String get errorPlanItemLimit =>
      'プランの有効な商品数の上限に達しました。使わない商品をアーカイブするか、サブスクリプションからアップグレードしてください。';

  @override
  String get errorPlanUserLimit =>
      'プランのユーザー数上限に達しました。サブスクリプションからアップグレードするか、他のユーザーを無効にしてください。';

  @override
  String get errorStockReverse => 'この仕入を戻すには在庫が不足しています（一部は販売済み）。';

  @override
  String get menuSettlement => '精算';

  @override
  String get setTitle => 'EraPay 精算';

  @override
  String get setCheck => '確認';

  @override
  String get setChecking => 'EraPay に確認中...';

  @override
  String get setArus => 'ARUS の金額';

  @override
  String get setEra => 'EraPay の金額';

  @override
  String get setArusHint => '有効な伝票の QRIS';

  @override
  String get setEraHint => 'EraPay で入金済み';

  @override
  String get setMatchedAll => '一致: ARUS と EraPay の金額が同じです。';

  @override
  String setDiffMore(String amount) {
    return '差額 $amount: EraPay で入金済みだが有効な伝票にない金額があります。';
  }

  @override
  String setDiffLess(String amount) {
    return '差額 $amount: EraPay で未入金の QRIS 伝票があります。';
  }

  @override
  String setCount(String count) {
    return '$count 件';
  }

  @override
  String get setFilterAll => 'すべて';

  @override
  String get setFilterAttention => '要確認';

  @override
  String get setFilterWaiting => '保留';

  @override
  String get setFilterMatched => '一致';

  @override
  String get setColArus => 'ARUS';

  @override
  String get setColEra => 'ERAPAY';

  @override
  String get setStatusLabel => 'ステータス';

  @override
  String get setIdLabel => 'EraPay ID';

  @override
  String get setIdCopied => 'ID をコピーしました';

  @override
  String get setNoId => 'ID なし';

  @override
  String get setStateMatched => '一致';

  @override
  String get setStateMatchedSub => 'EraPay で入金済みで、伝票にも記録済み';

  @override
  String get setStateWaiting => '保留';

  @override
  String get setStateWaitingSub => 'EraPay が未確定（QR 未払い）';

  @override
  String get setStateOrphan => '未記録';

  @override
  String get setStateOrphanSub => 'EraPay で入金済みだが伝票がありません';

  @override
  String get setStateRefund => '返金が必要';

  @override
  String get setStateRefundSub => '伝票は取消済み、金額は EraPay に残っています';

  @override
  String get setStateUnpaid => '未入金';

  @override
  String get setStateUnpaidSub => '伝票はあるが EraPay は失敗/期限切れ';

  @override
  String get setStateClosed => '未払い';

  @override
  String get setStateClosedSub => '請求は失敗/期限切れで、入金はありません';

  @override
  String get setEraSucceeded => '入金済み';

  @override
  String get setEraPending => '保留';

  @override
  String get setEraFailed => '失敗';

  @override
  String get setEraExpired => '期限切れ';

  @override
  String get setEraCancelled => 'キャンセル';

  @override
  String get setEraUnknown => '不明';

  @override
  String get setNotConfigured =>
      'この店舗では EraPay が未設定です。Web の支払方法で API キーを設定してください。';

  @override
  String get setEmpty => 'この期間に EraPay QRIS の取引はありません。';

  @override
  String setRefreshed(String count) {
    return 'EraPay から状態を更新: $count 件';
  }

  @override
  String get setTruncated => '最新300件に制限されています。期間を絞ってください。';

  @override
  String get setNote =>
      'EraPay の金額 = EraPay で入金済みの請求です。銀行口座への振込は EraPay のスケジュールに従い、ここではまだ確認できません。';

  @override
  String get loginOrEmail => 'またはメールでログイン';

  @override
  String get loginGoogle => 'Googleでログイン';

  @override
  String get googleCancelled => 'Googleログインがキャンセルされました。';

  @override
  String get googleFailed => 'Googleでログインできませんでした。もう一度お試しください。';

  @override
  String get mfaTitle => '2段階認証';

  @override
  String get mfaIntro => '認証アプリの6桁コード、またはリカバリーコードを入力してください。';

  @override
  String get mfaCode => '認証コード';

  @override
  String get mfaSubmit => '認証';

  @override
  String get mfaCancel => 'キャンセル';

  @override
  String get errorMfaCodeInvalid => '認証コードが正しくありません。';

  @override
  String get errorMfaTokenInvalid => '認証セッションの有効期限が切れました。もう一度ログインしてください。';

  @override
  String errorMfaCodeInvalidLeft(int count) {
    return '認証コードが正しくありません。一時ロックまであと$count回です。';
  }

  @override
  String get googleRegTitle => 'Googleで登録';

  @override
  String get googleRegIntro => 'ARUSアカウントを作成するため、事業情報を入力してください。';

  @override
  String get googleRegBusiness => '事業名';

  @override
  String get googleRegOutlet => '店舗名';

  @override
  String get googleRegPhone => '電話番号';

  @override
  String get googleRegTerms => '利用規約とプライバシーポリシーに同意します';

  @override
  String get googleRegSubmit => '登録';

  @override
  String get googleRegRequired => '必須項目です。';

  @override
  String get googleRegTermsRequired => '規約への同意が必要です。';

  @override
  String get errorGoogleNotRegistered => 'このGoogleアカウントは未登録です。';

  @override
  String get errorGoogleInvalidToken => 'Google認証に失敗したか期限切れです。もう一度お試しください。';

  @override
  String get errorGoogleEmailUnverified => 'Googleアカウントのメールが未確認です。';

  @override
  String get errorGoogleLinked => 'このアカウントは既に別のGoogleアカウントに連携されています。';

  @override
  String get errorGoogleDisabled => 'Googleログインは有効化されていません。';

  @override
  String get errorEmailTaken => 'このメールアドレスは既に登録されています。ログインしてください。';

  @override
  String get loginEraya => 'Eraya でログイン';

  @override
  String get erayaCancelled => 'Eraya ログインをキャンセルしました。';

  @override
  String get erayaFailed => 'Eraya でログインできませんでした。もう一度お試しください。';

  @override
  String get erayaRegTitle => 'Eraya で登録';

  @override
  String get errorErayaNotRegistered => 'この Eraya アカウントは未登録です。';

  @override
  String get errorErayaInvalidToken => 'Eraya の認証に失敗したか期限切れです。もう一度お試しください。';

  @override
  String get errorErayaEmailUnverified => 'Eraya アカウントのメールが未確認です。';

  @override
  String get errorErayaLinked => 'このアカウントは別の Eraya アカウントに連携済みです。';

  @override
  String get errorErayaDisabled => 'Eraya ログインは有効化されていません。';

  @override
  String get halloArusEmpty => '売上、在庫、仕入など、事業について何でも聞いてください。';

  @override
  String get halloArusHint => '質問を入力…';

  @override
  String get halloArusThinking => '処理中';

  @override
  String get itemsPhoto => '商品写真';

  @override
  String get itemsPhotoCamera => '写真を撮る';

  @override
  String get itemsPhotoGallery => 'ギャラリーから選択';

  @override
  String itemsPhotoSaved(String name) {
    return '$nameの写真を保存しました';
  }

  @override
  String get itemsPhotoFailed => '写真のアップロードに失敗しました';

  @override
  String get settingsTooltip => '設定';

  @override
  String get settingsTitle => '設定';

  @override
  String get settingsLanguage => '言語';

  @override
  String get settingsTextSize => '文字サイズ';

  @override
  String get settingsTheme => '表示';

  @override
  String get settingsUpdateHint => 'アプリの最新バージョンを確認';

  @override
  String get modeTooltip => 'モード';

  @override
  String get modeTitle => '作業モード';

  @override
  String get modeSalesName => '販売モード';

  @override
  String get modeSalesDesc => '販売重視：新規商品は自動でマイナス在庫を許可し、レジでは残り在庫を非表示にします。';

  @override
  String get modeStockName => '在庫モード';

  @override
  String get modeStockDesc => '在庫重視：在庫がマイナスにならないよう管理し、レジで残り在庫を表示します。';

  @override
  String get itemsPhotoAdd => '写真を追加';

  @override
  String get itemsPhotoReplace => '写真を変更';

  @override
  String get itemsPhotoDelete => '写真を削除';

  @override
  String get itemsPhotoMain => 'メインにする';

  @override
  String get itemsPhotoMainBadge => 'メイン';

  @override
  String itemsPhotoDeleteAsk(String name) {
    return '$nameのこの写真を削除しますか？';
  }

  @override
  String get itemsPhotoDeleted => '写真を削除しました';

  @override
  String get itemsPhotoLimit => '1商品につき最大5枚です';

  @override
  String get itemsPhotoEmpty => '写真はまだありません';

  @override
  String get commonDone => '完了';

  @override
  String get opnameTitle => 'クイック棚卸';

  @override
  String get opnameHint => '棚の実在庫を入力してください。数えない商品は空欄のままにします。';

  @override
  String get opnameSave => '棚卸を保存';

  @override
  String opnameSystem(String qty, String unit) {
    return 'システム在庫: $qty $unit';
  }

  @override
  String opnameDone(int n) {
    return '$n件を調整しました';
  }

  @override
  String get outboxTitle => '同期待ちの取引';

  @override
  String get notifTitle => '通知';

  @override
  String get notifEmpty => '通知はまだありません。';

  @override
  String get notifClear => 'すべて消去';

  @override
  String get notifMarkRead => '既読にする';

  @override
  String get notifRead => '既読';

  @override
  String get notifDelete => '削除';

  @override
  String get outboxSendNow => '今すぐ送信';

  @override
  String get outboxRetry => '再送信';

  @override
  String get outboxDelete => '削除';

  @override
  String outboxRejected(String code) {
    return 'サーバーに拒否されました（$code）— 要確認';
  }

  @override
  String get outboxSavedOffline =>
      'オフラインで保存しました。ネットワーク復旧後に自動送信され、正式な伝票番号は後で付きます。';

  @override
  String get errorOutboxPending =>
      '未送信のオフライン取引があります。インターネットに接続し、同期完了後にシフトを締めてください。';

  @override
  String get payCloseTitle => '支払い画面を閉じますか？';

  @override
  String get payCloseBody =>
      'QRISコードを作成済みで、支払い待ちです。再度開けます。金額が同じであれば同じQRを再利用します。';

  @override
  String get payCloseStay => 'このまま';

  @override
  String get payCloseLeave => '閉じる';

  @override
  String get payCloseTooltip => '閉じる';

  @override
  String get eraCheckStatus => '状況を確認';

  @override
  String get eraCheckStillPending =>
      'EraPayはまだこの支払いを確認していません。しばらくしてからもう一度お試しください。';

  @override
  String get eraCheckPaid => 'EraPayで支払い済み';

  @override
  String get eraCheckVoided => 'EraPayで未払い：売上を取消しました';

  @override
  String get payCancelTx => '取引をキャンセル';

  @override
  String get payCancelTitle => '取引をキャンセルしますか？';

  @override
  String get payCancelBody =>
      'カートを空にし、このQRISを破棄します。お客様が支払い済みの場合は、先にEraPayで確認してください。続行するには承認者のPINを入力してください。';

  @override
  String get payCancelConfirm => 'キャンセルして空にする';

  @override
  String get itemsOpname => '棚卸';

  @override
  String get serverProdDesc => '日常利用のメインサーバー。';

  @override
  String get serverEmuDesc => 'PC上の開発サーバー。テスト専用。';

  @override
  String get serverCustomTitle => 'その他のアドレス';

  @override
  String get serverCustomDesc => '独自のサーバーアドレスを入力（例: 同じネットワークのPCのIP）。';

  @override
  String get serverSecure => 'HTTPS · 暗号化';

  @override
  String get serverInsecure => 'HTTP · 暗号化なし';

  @override
  String get serverTest => '接続テスト';

  @override
  String get serverTesting => 'テスト中…';

  @override
  String serverOk(int ms) {
    return '接続OK · $ms ms';
  }

  @override
  String get serverFail => 'このアドレスに接続できません';

  @override
  String get qrisTokoTitle => '店舗QRIS';

  @override
  String get qrisTokoNone => 'QRISが未保存です';

  @override
  String get qrisTokoHint =>
      'このQRISがお客様の入金先口座(QRISGate)を決めます。必ずご自身の店舗の静的QRISに置き換えてください。';

  @override
  String get qrisTokoScan => '新しいQRISをスキャン';

  @override
  String get qrisTokoPaste => 'QRISテキストを貼り付け';

  @override
  String get qrisTokoPasteTitle => 'QRISテキストを貼り付け';

  @override
  String get qrisTokoPasteHint => '静的QRISのテキスト(000201…で始まる)';

  @override
  String get qrisTokoConfirmTitle => '店舗QRISを置き換えますか?';

  @override
  String get qrisTokoConfirmBody =>
      '以降のQRIS支払いは新しいQRISの口座に入金されます。ご自身の店舗のQRISか確認してください。';

  @override
  String get qrisTokoConfirmYes => 'QRISを置き換える';

  @override
  String get qrisTokoSaved => '店舗QRISを更新しました';

  @override
  String get errorQrisInvalid => 'QRISが無効です。金額なしの完全な静的店舗QRISを使用してください。';

  @override
  String get qrisTokoUpload => 'QRIS画像をアップロード';

  @override
  String get qrisTokoUploadFail =>
      '画像からQRISを読み取れませんでした。QRISが鮮明で全体が写っている写真またはスクリーンショットを選んでください。';

  @override
  String get qrisTokoUploadedLabel => 'アップロードした画像';

  @override
  String get qrisTokoSavedLabel => 'サーバーに保存された現在のQRIS';

  @override
  String get listenerTitle => 'EraPay Listener';

  @override
  String get listenerSubtitle => 'インストールまたは起動すると設定が自動入力されます';

  @override
  String get listenerNotInstalled =>
      'EraPay Listener が未インストールです。EraPay ダッシュボード(連携)からダウンロードしてください。';

  @override
  String get listenerActive => 'Listener 稼働中';

  @override
  String listenerStale(int minutes) {
    return 'Listener が $minutes 分間検出されていません。店舗の端末で Listener アプリを開いてください。';
  }

  @override
  String get listenerDownload => 'EraPay Listener をダウンロード';

  @override
  String get updateWaitingWifi => 'Wi-Fi 接続を待っています…';

  @override
  String get updateUseData => 'モバイルデータで更新をダウンロード';

  @override
  String get settingsUpdateWifiOnly => '更新は Wi-Fi のみでダウンロード';

  @override
  String get settingsUpdateWifiOnlyHint => 'オフにすると、モバイルデータでも自動でダウンロードします。';

  @override
  String get profileTitle => 'プロフィール';

  @override
  String get profileInfo => '情報';

  @override
  String get profileName => '氏名';

  @override
  String get profileEmail => 'メール';

  @override
  String get profileEmailHint => 'メールアドレスは変更できません。';

  @override
  String get profilePhone => '電話番号';

  @override
  String get profileJob => '役職';

  @override
  String get profileLocation => '場所';

  @override
  String get profileBio => '自己紹介';

  @override
  String get profileSaved => 'プロフィールを保存しました。';

  @override
  String get profileNameRequired => '氏名は必須です。';

  @override
  String get profileSecurity => 'パスワード';

  @override
  String get profilePwCurrent => '現在のパスワード';

  @override
  String get profilePwNew => '新しいパスワード';

  @override
  String get profilePwConfirm => '新しいパスワード（確認）';

  @override
  String get profilePwChange => 'パスワードを変更';

  @override
  String get profilePwHint => '10文字以上で英字と数字を含めてください。変更後はすべての端末がログアウトされます。';

  @override
  String get profilePwWeak => 'パスワードが弱すぎます。10文字以上で英字と数字を含めてください。';

  @override
  String get profilePwMismatch => '新しいパスワードが一致しません。';

  @override
  String get profilePwWrong => '現在のパスワードが違います。';

  @override
  String get profilePwDone => 'パスワードを変更しました。もう一度ログインしてください。';

  @override
  String get profilePinTitle => '承認者PIN';

  @override
  String get profilePinNote => 'レジでの重要な操作（価格変更、取消、店舗切替）を承認する6桁のPINです。';

  @override
  String get profilePinSet => 'PINは設定済みです。';

  @override
  String get profilePinUnset => 'PINは未設定です。';

  @override
  String get profilePinPassword => 'アカウントのパスワード（確認）';

  @override
  String get profilePin => '新しいPIN（6桁）';

  @override
  String get profilePin2 => 'PIN（確認）';

  @override
  String get profilePinSave => 'PINを保存';

  @override
  String get profilePinSaved => 'PINを保存しました。';

  @override
  String get profilePinMismatch => 'PINが一致しません。';

  @override
  String get profilePinFormat => 'PINは6桁の数字で入力してください。';

  @override
  String get profilePinWeak => 'PINが推測されやすいです（同じ数字や連続数字）。';

  @override
  String get reportFilter => '詳細フィルター';

  @override
  String get reportFilterReset => 'フィルターをリセット';

  @override
  String get reportStatusAll => 'すべて';

  @override
  String get reportStatusCompleted => '完了';

  @override
  String get reportCategory => 'カテゴリ';

  @override
  String get reportSearch => '検索（Enter）';

  @override
  String get reportSumSales => '伝票数';

  @override
  String get reportSumCustomers => '顧客数';

  @override
  String get reportSumItems => '商品数';

  @override
  String get reportSumVoid => '取消';

  @override
  String get reportSumPaid => '支払済';

  @override
  String get reportSumGrandTotal => '売上合計';

  @override
  String get saleBtnPrint => '印刷';

  @override
  String get saleBtnVoid => '取消';

  @override
  String get reportCustomRange => '期間を指定';

  @override
  String get setConfirm => '成功を確定';

  @override
  String get setConfirmTitle => '支払い成功を確定しますか？';

  @override
  String get setConfirmBody =>
      'EraPayを待たずに手動で支払い済みにします。承認者のPINが必要で、監査ログに記録されます。';

  @override
  String get setConfirmDo => '確定';

  @override
  String get setConfirmed => '支払い済みにしました。';

  @override
  String get setChecked => 'EraPayの状態を更新しました。';

  @override
  String get fnbDineIn => '店内';

  @override
  String get fnbTakeaway => '持ち帰り';

  @override
  String get fnbService => '提供方法';

  @override
  String fnbServiceCharge(String pct) {
    return 'サービス料 $pct%';
  }

  @override
  String get fnbSoldOut => 'このメニューは売り切れです。';

  @override
  String optionRequired(int n) {
    return '必須（$n個）';
  }

  @override
  String optionOptional(int n) {
    return '任意（最大$n個）';
  }

  @override
  String get optionSoldOut => 'すべて品切れです。';

  @override
  String get lineNote => '商品のメモ';

  @override
  String get lineNoteHint => 'メモ（例：砂糖なし）';

  @override
  String get outboxServiceWaived => 'オフラインのため、サービス料はかかりません。上記の合計を請求してください。';

  @override
  String receiptQueue(int no) {
    return '注文 $no';
  }

  @override
  String get errorOrderClosed => 'この注文はすでに支払い済み、取り消し済み、または統合済みです。';

  @override
  String get errorOrderChanged => 'この注文は変更されました。内容を確認してからやり直してください。';

  @override
  String get errorOrderPartlyPaid => 'この注文は一部支払い済みのため、統合や全体の取り消しはできません。';

  @override
  String get errorOrderLinePaid => 'この商品は一部または全部が支払い済みのため、取り消せません。';

  @override
  String get errorTableOccupied => 'このテーブルは未会計の注文で使用中です。';

  @override
  String get errorTableUnavailable => 'このテーブルは見つからないか、アーカイブされています。';

  @override
  String get errorFnbDisabled => 'この店舗ではレストランモードが有効ではありません。';

  @override
  String get errorOptionRequired =>
      'メニューのオプションが不足または超過しています。その行を削除して追加し直してください。';

  @override
  String get errorOptionUnavailable =>
      'メニューのオプションが品切れか変更されています。その行を削除して追加し直してください。';

  @override
  String get waiterTitle => 'ホールモード';

  @override
  String waiterSend(int n) {
    return 'キッチンへ送信（$n）';
  }

  @override
  String get waiterSending => '送信中…';

  @override
  String get waiterResend => '再送信';

  @override
  String waiterSent(String order) {
    return '$order をキッチンへ送信しました。';
  }

  @override
  String get waiterUnsent =>
      '未送信です。キッチンに届いていない可能性があります。「再送信」を押してください。二重に記録されることはありません。';

  @override
  String get waiterUnsentList => 'キッチンへ未送信';

  @override
  String waiterUnsentCount(int n) {
    return '未送信 $n 件';
  }

  @override
  String get waiterStale => 'ネットワークに接続できません。表示内容が古い可能性があります。';

  @override
  String get waiterDiscard => '未送信の商品を破棄';

  @override
  String get waiterDiscardAsk =>
      'この端末から商品を削除します。送信済みの場合はキッチンに届いている可能性があります。注文一覧を確認してください。';

  @override
  String get waiterTabMenu => 'メニュー';

  @override
  String get waiterTabOrder => '注文';

  @override
  String get waiterNewItems => '新しい商品';

  @override
  String get waiterEstimate => '新しい商品（概算）';

  @override
  String get waiterOrdered => '注文済み';

  @override
  String get waiterEmpty => '商品がありません。メニュータブから選んでください。';

  @override
  String get waiterGuest => 'お客様名（任意）';

  @override
  String get waiterTables => 'テーブル';

  @override
  String get waiterOtherOrders => 'テーブルなしの注文';

  @override
  String get waiterNoTables => 'この店舗にはまだテーブルがありません。';

  @override
  String get waiterFree => '空席';

  @override
  String get waiterTotal => '注文合計';

  @override
  String get waiterPaid => '支払い済み';

  @override
  String get waiterDeposit => '予約前受金';

  @override
  String get waiterRemaining => '残り';

  @override
  String get waiterMove => 'テーブル移動';

  @override
  String get waiterMoveHint => '空席を選んでください。';

  @override
  String waiterMoved(String table) {
    return '$table に移動しました。';
  }

  @override
  String get waiterMerge => '注文の統合';

  @override
  String get waiterMergeHint => '統合先の注文を選んでください。全商品が移ります。';

  @override
  String waiterMergeAsk(String from, String into) {
    return '$from を $into に統合しますか? 統合した注文は元に戻せません。';
  }

  @override
  String get waiterMergeEmpty => '統合できる他の注文がありません。';

  @override
  String waiterMerged(String into) {
    return '$into に統合しました。';
  }

  @override
  String get waiterUnsentFirst => '先に新しい商品を送信してください。';

  @override
  String waiterCancelItem(String name) {
    return '$name を取り消す';
  }

  @override
  String get waiterCancelHint => 'この商品の全数量が会計から外れ、キッチンに通知されます。';

  @override
  String waiterCancelledBy(String by, String approver) {
    return '$by（承認: $approver）';
  }

  @override
  String waiterReady(int n) {
    return '提供できます（$n）';
  }

  @override
  String waiterNowReady(String order, String items) {
    return '提供できます: $order（$items）';
  }

  @override
  String get waiterServed => '提供済み';

  @override
  String get waiterStatusNew => '新規';

  @override
  String get waiterStatusCooking => '調理中';

  @override
  String get waiterStatusReady => '完成';
}
