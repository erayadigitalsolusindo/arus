// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get appName => 'ARUS';

  @override
  String get loginTitleLine1 => 'Cashier Access';

  @override
  String get loginTitleLine2 => 'ARUS (Aciraba Upgrade System)';

  @override
  String get loginSubtitle => 'Sign in to continue to your workspace';

  @override
  String get loginEmail => 'Email address';

  @override
  String get loginEmailHint => 'you@company.com';

  @override
  String get loginPassword => 'Password';

  @override
  String get loginShowPassword => 'Show password';

  @override
  String get loginHidePassword => 'Hide password';

  @override
  String get loginRemember => 'Keep me signed in';

  @override
  String get loginSubmit => 'Sign in';

  @override
  String get loginEmailRequired => 'Email is required.';

  @override
  String get loginEmailInvalid => 'Invalid email format.';

  @override
  String get loginPasswordRequired => 'Password is required.';

  @override
  String get loginServer => 'Server';

  @override
  String get logout => 'Sign out';

  @override
  String homeWelcome(String name) {
    return 'Welcome, $name';
  }

  @override
  String get homeOutlet => 'Active outlet';

  @override
  String get homeTenant => 'Business';

  @override
  String get homeComingSoon => 'The cashier screen is being prepared.';

  @override
  String get errorNetwork => 'Cannot reach the server.';

  @override
  String get errorTimeout => 'The server did not respond. Try again.';

  @override
  String get errorUnknown => 'Something went wrong. Try again.';

  @override
  String get errorInvalidCredentials => 'Incorrect email or password.';

  @override
  String errorInvalidCredentialsLeft(int count) {
    return 'Incorrect email or password. $count attempts left before the account is temporarily locked.';
  }

  @override
  String get errorAccountDisabled =>
      'Your account is disabled. Contact your administrator.';

  @override
  String get errorNoOutlet =>
      'Your account has no active outlet. Contact your administrator.';

  @override
  String errorAccountLocked(int minutes) {
    return 'Too many failed attempts. Try again in $minutes minutes.';
  }

  @override
  String get errorRateLimited => 'Too many attempts. Try again in a moment.';

  @override
  String get errorUnavailable =>
      'Service temporarily unavailable. Try again later.';

  @override
  String get errorInternal => 'A server error occurred.';

  @override
  String get errorSessionInvalid =>
      'Your session has ended. Please sign in again.';

  @override
  String get themeSystem => 'System';

  @override
  String get themeLight => 'Light';

  @override
  String get themeDark => 'Dark';

  @override
  String get textSizeTooltip => 'Text size';

  @override
  String get textSizeTitle => 'Text size';

  @override
  String get textSizeSample => 'Sample text: Iced latte Rp 18,000';

  @override
  String get textSizeDecrease => 'Smaller';

  @override
  String get textSizeIncrease => 'Larger';

  @override
  String get textSizeReset => 'Reset';

  @override
  String get textSizeDone => 'Done';

  @override
  String themeTooltip(String mode) {
    return 'Theme: $mode';
  }

  @override
  String get posTitle => 'Cashier';

  @override
  String get posSearchHint => 'Search name, code or barcode';

  @override
  String get posSearchEmpty => 'No items found.';

  @override
  String get posCartTitle => 'Cart';

  @override
  String posItemsCount(int count) {
    return '$count items';
  }

  @override
  String get posSubtotal => 'Subtotal';

  @override
  String get posDiscount => 'Discount';

  @override
  String get posTaxLine => 'Tax';

  @override
  String get posOtherCost => 'Other costs';

  @override
  String get posTotal => 'Total';

  @override
  String get posConfirm => 'Pay';

  @override
  String get posViewCart => 'View cart';

  @override
  String get posPay => 'Pay';

  @override
  String get posTaxToggle => 'Apply tax';

  @override
  String get posClearCart => 'Clear cart';

  @override
  String get posClearCartAsk => 'Clear the cart?';

  @override
  String get posClearCartAskBody =>
      'Everything in the cart will be removed and can\'t be restored.';

  @override
  String get posClearCartYes => 'Yes, clear';

  @override
  String get posClearCartNo => 'Keep';

  @override
  String posInCart(String qty, String unit) {
    return 'Buy: $qty $unit';
  }

  @override
  String get posAddedToCart => 'Added';

  @override
  String get posQtyAdd => 'Add to cart';

  @override
  String get posRemoveLine => 'Remove';

  @override
  String posStock(String qty) {
    return 'Stock $qty';
  }

  @override
  String posStockShort(String qty) {
    return 'Not enough stock ($qty available)';
  }

  @override
  String get posBelowCost => 'Price below cost';

  @override
  String get posQuoteFailed => 'Could not calculate totals.';

  @override
  String get posPanelOutlet => 'Outlet';

  @override
  String get posPanelCashier => 'Cashier';

  @override
  String get posPanelBusiness => 'Business';

  @override
  String get posPanelShift => 'Shift';

  @override
  String get posPanelToggle => 'Outlet info';

  @override
  String get posBackHome => 'Back to home';

  @override
  String posShiftOpenedAt(String time) {
    return 'Opened $time';
  }

  @override
  String get posShiftNone => 'No shift yet';

  @override
  String get shiftOpenTitle => 'Open shift';

  @override
  String get shiftOpenHint =>
      'Enter the opening cash in the drawer before you start selling.';

  @override
  String get shiftOpeningCash => 'Opening cash (\$)';

  @override
  String get shiftOpenSubmit => 'Open shift';

  @override
  String get payTitle => 'Payment';

  @override
  String get payMethod => 'Method';

  @override
  String get payAmount => 'Amount (\$)';

  @override
  String get payExact => 'Exact amount';

  @override
  String get payAddMethod => 'Add method';

  @override
  String get payRef => 'Reference no.';

  @override
  String get payEraGenerate => 'Create QRIS code';

  @override
  String get payEraPartner => 'Partner Payment';

  @override
  String get payEraPartnerOpen => 'Open payment page';

  @override
  String get payEraRegenerate => 'Create new QR';

  @override
  String get payEraCreating => 'Creating QR...';

  @override
  String get qrShare => 'Share';

  @override
  String get qrZoomHint => 'Pinch to zoom';

  @override
  String payEraScan(String amount) {
    return 'Ask the customer to scan and pay $amount';
  }

  @override
  String get payEraBreakTotal => 'Transaction total';

  @override
  String get payEraBreakCode => 'Unique code';

  @override
  String get payEraBreakPay => 'Total to pay';

  @override
  String payEraCodeNote(String base) {
    return 'The unique code goes to the store account; the receipt stays at $base.';
  }

  @override
  String get payEraWaiting =>
      'Waiting for payment... the sale is saved automatically once paid.';

  @override
  String get payEraPaid => 'QRIS payment received';

  @override
  String get payEraFailed => 'QRIS payment failed. Create a new QR.';

  @override
  String get payEraExpired => 'QR expired. Create a new QR.';

  @override
  String get payEraCancelled => 'Payment cancelled. Create a new QR.';

  @override
  String get payEraNeedPaid => 'Create the QR and wait for the payment.';

  @override
  String get payEraForceShow => 'EraPay not responding? Force save';

  @override
  String get payEraForceHint =>
      'Force save: the sale is saved and flagged \"check with EraPay\", then reconciled automatically. If it turns out unpaid, the sale is voided and stock restored. Owner/Supervisor approval required.';

  @override
  String get payEraPendingTitle => 'QRIS payment not verified yet';

  @override
  String get payEraPendingNotice =>
      'The sale is flagged \"check with EraPay\" and reconciled automatically. If it turns out unpaid, the sale is voided automatically and stock restored.';

  @override
  String get errorEraDisabled =>
      'EraPay integration is not enabled on the server.';

  @override
  String get errorEraNotConfigured =>
      'No EraPay API key is set for this store. Ask the owner to set it under Payment Methods (web).';

  @override
  String get errorEraRejected => 'EraPay rejected this QRIS charge.';

  @override
  String get errorEraUnavailable => 'Cannot reach EraPay, please retry.';

  @override
  String get errorEraNotPaid =>
      'The QRIS payment is unpaid, mismatched, or already used by another sale.';

  @override
  String get payTotalDue => 'Amount due';

  @override
  String get payPaid => 'Paid';

  @override
  String get payChange => 'Change';

  @override
  String payShortBy(String amount) {
    return 'Short by $amount';
  }

  @override
  String get payItemsTitle => 'Items purchased';

  @override
  String get paySubmit => 'Process Payment';

  @override
  String get payProcessing => 'Processing...';

  @override
  String get paySuccessTitle => 'Sale completed';

  @override
  String paySuccessDoc(String docNo) {
    return 'Receipt no. $docNo';
  }

  @override
  String get payNewSale => 'New sale';

  @override
  String payChangeDue(String amount) {
    return 'Change $amount';
  }

  @override
  String get errorShiftRequired => 'Open a shift before selling.';

  @override
  String get errorStockInsufficient => 'Not enough stock for one of the items.';

  @override
  String get errorValidation => 'Some fields are invalid. Please check.';

  @override
  String get errorForbidden => 'You do not have permission for this action.';

  @override
  String get errorIdempotencyMismatch =>
      'The request conflicts with a previous transaction. Try again.';

  @override
  String get errorMethodInactive => 'The payment method is inactive.';

  @override
  String get errorEditWindow => 'Outside the edit window.';

  @override
  String get serverTitle => 'Server address';

  @override
  String get serverHelp =>
      'Choose the ARUS server. To test on a physical phone, type your computer\'s IP on the same network, e.g. http://192.168.1.10:8080.';

  @override
  String get serverLabel => 'Server address';

  @override
  String get serverInvalid =>
      'Must start with http:// or https:// and include a host.';

  @override
  String get save => 'Save';

  @override
  String get posCartEmptyTitle => 'Your cart is empty';

  @override
  String get posCartEmptyHint => 'Pick items to start selling';

  @override
  String get languageTooltip => 'Language';

  @override
  String get languageSystem => 'Follow phone';

  @override
  String get outletSwitch => 'Switch outlet';

  @override
  String get outletSwitchTitle => 'Choose outlet';

  @override
  String outletSwitched(String name) {
    return 'Now at $name';
  }

  @override
  String get outletApprovalTitle => 'Outlet switch approval';

  @override
  String outletApprovalBody(String name) {
    return 'Switching to $name from the register needs Owner/Supervisor approval. The current cart will be cleared.';
  }

  @override
  String get outletApprovalNone => 'No approver at the destination outlet.';

  @override
  String get outletApprover => 'Approver';

  @override
  String get outletPin => 'Approver PIN (6 digits)';

  @override
  String get outletApprovalConfirm => 'Approve & switch';

  @override
  String get errorPinRequired => 'Owner/Supervisor approval (PIN) is required.';

  @override
  String get errorInvalidPin => 'Wrong approver or PIN.';

  @override
  String get errorPinLocked =>
      'PIN is temporarily locked after too many attempts. Try again later.';

  @override
  String get posShiftCloseTooltip => 'Close shift';

  @override
  String get posSalesTodayTooltip => 'Sales';

  @override
  String shiftCloseTitle(String doc) {
    return 'Close shift $doc';
  }

  @override
  String get shiftCloseBody =>
      'Count the physical money for each method and enter it below. Any difference needs a note and Owner/Supervisor approval.';

  @override
  String shiftCloseOpened(String time) {
    return 'Opened $time';
  }

  @override
  String shiftCloseSales(String count, String total) {
    return '$count sales, $total';
  }

  @override
  String shiftCloseVoid(String count) {
    return '$count voided';
  }

  @override
  String shiftCloseReceivable(String amount) {
    return 'Receivable $amount';
  }

  @override
  String get shiftColExpected => 'Expected';

  @override
  String get shiftColCounted => 'Counted (\$)';

  @override
  String get shiftColDiff => 'Difference';

  @override
  String get shiftFillExpected => 'Fill with expected';

  @override
  String get shiftTotalDiff => 'Total difference';

  @override
  String get shiftNote => 'Difference note';

  @override
  String get shiftNoteHint => 'Explain the difference (min. 3 characters)';

  @override
  String get shiftNeedApproval =>
      'There is a difference: Owner/Supervisor approval is required.';

  @override
  String get shiftApprovalNone => 'No approver at this outlet.';

  @override
  String get shiftCloseSubmit => 'Close shift';

  @override
  String get shiftChangedNotice =>
      'New sales came in since the recap was shown. It has been reloaded; check your count again.';

  @override
  String shiftClosedTitle(String doc) {
    return 'Shift $doc closed';
  }

  @override
  String get shiftClosedBody => 'The recap is frozen and saved on the server.';

  @override
  String get shiftTotalExpected => 'Expected';

  @override
  String get shiftTotalCounted => 'Counted';

  @override
  String get shiftOpenNew => 'Open new shift';

  @override
  String get shiftDone => 'Done';

  @override
  String get errorShiftRecapChanged =>
      'New sales came in since the recap was shown. Reload the recap and count again.';

  @override
  String get errorShiftDiffNote => 'A difference requires a note and approval.';

  @override
  String get errorShiftClosed => 'This shift is already closed.';

  @override
  String get errorShiftAlreadyOpen =>
      'Your shift at this outlet is already open.';

  @override
  String get salesTodayTitle => 'Active shift sales';

  @override
  String salesTodaySummary(String count, String total) {
    return '$count sales, $total';
  }

  @override
  String get salesTodaySearch => 'Search receipt number';

  @override
  String get salesTodayEmpty => 'No sales yet.';

  @override
  String get salesTodayTruncated => 'List truncated; narrow it with search.';

  @override
  String get saleVoidAction => 'Void sale';

  @override
  String saleVoidTitle(String docNo) {
    return 'Void sale $docNo?';
  }

  @override
  String get saleVoidReasonLabel => 'Reason (min. 3 characters)';

  @override
  String get saleVoidConfirm => 'Void sale';

  @override
  String get locTitle => 'Outlet location';

  @override
  String get locBody =>
      'ARUS uses this device\'s GPS location to update the location of the outlet you are working in. Location is read only when the app opens or when you choose an outlet, and location permission is required.';

  @override
  String get locAllow => 'Allow location';

  @override
  String get locDenied =>
      'Location permission was denied. Open Settings and allow Location for ARUS.';

  @override
  String get locServiceOff =>
      'Device GPS is off. Turn on location so the outlet position can be updated.';

  @override
  String get locOpenSettings => 'Open Settings';

  @override
  String get saleVoidBadge => 'VOID';

  @override
  String saleReturnedBadge(String amount) {
    return 'Returned $amount';
  }

  @override
  String get saleCreditBadge => 'Credit';

  @override
  String saleDetailCashier(String name) {
    return 'Cashier $name';
  }

  @override
  String saleDetailMember(String name) {
    return 'Member $name';
  }

  @override
  String saleVoidReason(String reason) {
    return 'Void reason: $reason';
  }

  @override
  String get saleSubtotal => 'Subtotal';

  @override
  String get saleDiscount => 'Discount';

  @override
  String get saleTax => 'Tax';

  @override
  String get saleOtherCost => 'Other charges';

  @override
  String get saleTotal => 'Total';

  @override
  String get salePaid => 'Paid';

  @override
  String get saleChange => 'Change';

  @override
  String get saleReceivable => 'Receivable';

  @override
  String get posScanTooltip => 'Scan barcode with camera';

  @override
  String get scanTitle => 'Scan items';

  @override
  String get scanTorch => 'Torch';

  @override
  String get scanSwitchCamera => 'Switch camera';

  @override
  String get scanHint => 'Point the camera at an item barcode';

  @override
  String get scanDone => 'Done';

  @override
  String get scanPermissionDenied =>
      'Camera permission denied. Allow camera access for ARUS in phone settings.';

  @override
  String get scanCameraError => 'The camera could not be opened.';

  @override
  String scanAdded(String name) {
    return '$name added to cart';
  }

  @override
  String scanNotFound(String code) {
    return 'Code $code not found';
  }

  @override
  String scanAmbiguous(String code) {
    return 'Code $code matches several items; search manually';
  }

  @override
  String get memberChoose => 'Choose member';

  @override
  String get memberChange => 'Change member';

  @override
  String get memberGeneral => 'Walk-in customer';

  @override
  String get memberSearchHint => 'Search name, code, or phone';

  @override
  String get memberSearchEmpty => 'No member found.';

  @override
  String get memberRemove => 'Remove member';

  @override
  String memberPoints(int points) {
    return '$points points';
  }

  @override
  String memberPointsAndDeposit(int points, String deposit) {
    return '$points points · deposit $deposit';
  }

  @override
  String memberEarn(int points) {
    return '+$points points';
  }

  @override
  String get memberRedeemTitle => 'Redeem points';

  @override
  String memberRedeemAvailable(int points, String value) {
    return 'Up to $points points can be redeemed (worth $value)';
  }

  @override
  String get memberRedeemField => 'Points to redeem';

  @override
  String get memberRedeemAll => 'All';

  @override
  String get memberRedeemNone =>
      'This member\'s points can\'t be redeemed on this sale yet.';

  @override
  String get memberRedeemReset => 'Cancel redemption';

  @override
  String get memberRedeemDone => 'Apply';

  @override
  String memberRedeemValue(String amount) {
    return 'Discount $amount';
  }

  @override
  String get errorRedeemInvalid =>
      'Redeemed points exceed the limit. Lower the amount.';

  @override
  String payDepositOver(String amount) {
    return 'Deposit exceeds balance ($amount)';
  }

  @override
  String get adjustTitle => 'Change price / discount';

  @override
  String get adjustBody =>
      'Needs approval from an approver (Owner/Supervisor) with their PIN.';

  @override
  String get adjustItem => 'Item';

  @override
  String get adjustListPrice => 'List price';

  @override
  String get adjustTabPrice => 'Change price';

  @override
  String get adjustTabDiscount => 'Discount';

  @override
  String get adjustNewPrice => 'New unit price (\$)';

  @override
  String get adjustDiscountRp => 'Discount (\$)';

  @override
  String get adjustDiscountPct => 'Discount (%)';

  @override
  String get adjustUnitTotal => 'Line total';

  @override
  String get adjustUnitPerUnit => 'Per unit';

  @override
  String adjustPercentPreview(String amount) {
    return 'Discount $amount per unit';
  }

  @override
  String get adjustChecking => 'Checking PIN...';

  @override
  String get adjustApply => 'Apply';

  @override
  String get adjustReset => 'Reset to list price';

  @override
  String get adjustEditTooltip => 'Change price / discount';

  @override
  String get adjustBadgePrice => 'Price changed';

  @override
  String adjustBadgeDiscount(String amount) {
    return 'Discount $amount';
  }

  @override
  String adjustApprovedBy(String name) {
    return 'approved by $name';
  }

  @override
  String get paySurcharge => 'Payment method fee';

  @override
  String get payCharged => 'Charged to customer';

  @override
  String payFeeCustomer(String rate, String fee, String amount) {
    return 'Fee $rate = $fee, charged to the customer (customer pays $amount)';
  }

  @override
  String payFeeStore(String rate, String fee) {
    return 'Fee $rate = $fee, borne by the store';
  }

  @override
  String paySurchargeDone(String surcharge, String charged) {
    return 'Method fee $surcharge · charged $charged';
  }

  @override
  String get costsTitle => 'Note & other costs';

  @override
  String get costsHint =>
      'Itemised other costs (max 20), e.g. shipping or packing.';

  @override
  String get costsName => 'Cost name';

  @override
  String get costsAmount => 'Amount (\$)';

  @override
  String get costsRemove => 'Remove';

  @override
  String get costsAdd => 'Add cost';

  @override
  String get costsTotal => 'Other costs total';

  @override
  String get costsDone => 'Apply';

  @override
  String get costsClear => 'Clear all';

  @override
  String get posCostsButton => 'Note & other costs';

  @override
  String posTaxStore(String pct) {
    return 'Store tax ($pct%)';
  }

  @override
  String posTaxGov(String pct) {
    return 'Government tax ($pct%)';
  }

  @override
  String get posCostUnnamed => 'Other cost';

  @override
  String get payModePay => 'Pay';

  @override
  String get payModeCredit => 'Credit';

  @override
  String get payCreditNoMember =>
      'Credit is for members only. Choose a member in the cart first.';

  @override
  String get payCreditNotNeeded =>
      'The down payment already covers the total; use Pay mode.';

  @override
  String get payCreditDpAdd => 'Add down payment (DP)';

  @override
  String get payCreditReceivable => 'Receivable (unpaid balance)';

  @override
  String get payCreditDue => 'Due';

  @override
  String payCreditDueDays(int days) {
    return '$days days after the sale';
  }

  @override
  String get payCreditNoDue => 'No due date';

  @override
  String get payCreditLimit => 'Credit limit';

  @override
  String get payCreditNoLimit => 'Unlimited';

  @override
  String get payCreditOutstanding => 'Current receivable';

  @override
  String get payCreditAfter => 'Receivable after this sale';

  @override
  String get payCreditOverLimit =>
      'Over the member\'s credit limit. Needs an approver and their PIN.';

  @override
  String get payCreditSameApprover =>
      'The same approver (price/discount change) is used for the credit limit.';

  @override
  String get errorCreditLimit =>
      'Member\'s receivable exceeds the credit limit. Needs approver (PIN) approval.';

  @override
  String paySuccessReceivable(String amount) {
    return 'Receivable $amount';
  }

  @override
  String paySuccessDue(String date) {
    return 'Due $date';
  }

  @override
  String get pendingHoldTitle => 'Hold sale';

  @override
  String get pendingLabel => 'Label (optional)';

  @override
  String get pendingLabelHint => 'Customer name or a description';

  @override
  String get pendingHold => 'Hold';

  @override
  String get pendingHoldTooltip => 'Hold sale';

  @override
  String get pendingListTooltip => 'Waiting transactions';

  @override
  String pendingFull(int max) {
    return 'Pending list is full (max $max). Open or delete one first.';
  }

  @override
  String pendingSaved(int no) {
    return 'Sale held as Pending $no';
  }

  @override
  String pendingOpened(int no) {
    return 'Pending $no opened';
  }

  @override
  String pendingOpenedSwapped(int no, int saved) {
    return 'Pending $no opened; previous items saved as Pending $saved';
  }

  @override
  String pendingTitle(int count, int max) {
    return 'Waiting transactions ($count/$max)';
  }

  @override
  String get pendingHint =>
      'Stored on this phone, expires after 24 hours. Prices and stock are recalculated when opened.';

  @override
  String get pendingEmpty => 'No pending sales.';

  @override
  String pendingNo(int no) {
    return 'Pending $no';
  }

  @override
  String pendingLines(int count) {
    return '$count lines';
  }

  @override
  String get pendingDelete => 'Delete';

  @override
  String pendingDeleteAsk(int no) {
    return 'Delete Pending $no?';
  }

  @override
  String get payEraWaitBg => 'Wait for payment, serve next';

  @override
  String get payEraWaitBgHint =>
      'The cart & this QR are parked in Pending Receipts. Payment is checked automatically while the cashier screen is open; a sound plays when paid. Suggested wait limit: 10 minutes.';

  @override
  String pendingEraParked(int no) {
    return 'Pending $no: waiting for QRIS payment. Carry on with the next customer.';
  }

  @override
  String pendingEraWaiting(String amount) {
    return 'Waiting for $amount';
  }

  @override
  String pendingEraLeft(String time) {
    return '$time left';
  }

  @override
  String get pendingEraOver => 'over 10 min';

  @override
  String get pendingEraPaid =>
      'PAID: open this receipt, it saves automatically';

  @override
  String get pendingEraDead => 'QR failed/expired: open it to create a new QR';

  @override
  String pendingEraPaidToast(String name, String amount) {
    return '$name paid: $amount. Open it in Pending Receipts to save.';
  }

  @override
  String get pendingEraCheck => 'Check payment';

  @override
  String get pendingEraCheckFailed =>
      'Could not reach the server. Try checking again.';

  @override
  String pendingEraNotYet(String label) {
    return '$label: no payment received yet.';
  }

  @override
  String get pendingEraLimit =>
      'Suggested QRIS wait limit is 10 minutes from QR creation. Pending receipts are never deleted automatically: if overdue and unpaid, delete manually.';

  @override
  String pendingEraDeleteAsk(int no) {
    return 'Pending $no still has a QRIS charge. If the customer already paid, the money arrives without a receipt. Delete anyway?';
  }

  @override
  String get shortcutsEmpty =>
      'No shortcuts yet. Tap the icon on the right to set them up.';

  @override
  String get shortcutsManage => 'Manage item shortcuts';

  @override
  String get shortcutsTitle => 'Item shortcuts';

  @override
  String get shortcutsHint =>
      'Your 16 slots, the same as on the web cashier. Tap a slot to assign an item.';

  @override
  String get shortcutsSlotEmpty => 'Empty — tap to assign an item';

  @override
  String get shortcutsInactive => 'Item inactive';

  @override
  String get shortcutsClear => 'Clear slot';

  @override
  String get salespersonLabel => 'Salesperson';

  @override
  String get salespersonNone => 'General (no salesperson)';

  @override
  String get salespersonSearch => 'Search salesperson';

  @override
  String get salespersonEmpty => 'No salesperson found.';

  @override
  String get payQuickAmounts => 'Cash received';

  @override
  String get categoryAll => 'All';

  @override
  String get noteLabel => 'Sale note';

  @override
  String get noteHint => 'E.g. customer name, hold, delivery address';

  @override
  String homeGreetMorning(String name) {
    return 'Good morning, $name';
  }

  @override
  String homeGreetNoon(String name) {
    return 'Good afternoon, $name';
  }

  @override
  String homeGreetAfternoon(String name) {
    return 'Good evening, $name';
  }

  @override
  String homeGreetNight(String name) {
    return 'Good night, $name';
  }

  @override
  String get homeTodayTitle => 'Today\'s sales';

  @override
  String get homeTodayNotes => 'Receipts';

  @override
  String get homeShiftLabel => 'Shift';

  @override
  String get homeStallHint => 'Tap to start selling';

  @override
  String get errorNoCashMethod => 'The cash payment method is not available.';

  @override
  String get updateTitle => 'Update available';

  @override
  String updateVersions(String current, String latest) {
    return 'Installed $current → new version $latest';
  }

  @override
  String get updateBody => 'Update ARUS to the latest version to continue.';

  @override
  String get updateNow => 'Update now';

  @override
  String get updCheckTitle => 'Check for updates';

  @override
  String get updChecking => 'Checking for updates…';

  @override
  String get updUpToDate => 'You are up to date';

  @override
  String get updUpToDateBody => 'You are using the latest version of ARUS.';

  @override
  String get updFailedTitle => 'Could not check';

  @override
  String get updPlayUnavailable =>
      'Could not reach Google Play. Check your connection and try again.';

  @override
  String get updPlayBody =>
      'A new version of ARUS is on Google Play. Update to get fixes and new features.';

  @override
  String get updForcedBody => 'This update is required to keep using ARUS.';

  @override
  String get updLater => 'Later';

  @override
  String get updReadyTitle => 'Update ready to install';

  @override
  String get updReadyBody =>
      'The update has been downloaded. Restart the app to install it.';

  @override
  String get updRestart => 'Restart & install';

  @override
  String get updAvailableBadge => 'New version available';

  @override
  String get updateRetry => 'Try again';

  @override
  String get updateDownloading => 'Downloading update…';

  @override
  String get updateInstalling => 'Opening installer…';

  @override
  String get updatePermission =>
      'Allow ARUS to install apps on the screen that just opened, then come back and tap Update now.';

  @override
  String get updateFailed =>
      'The update could not be downloaded. Check your connection and try again.';

  @override
  String appVersion(String version) {
    return 'Version $version';
  }

  @override
  String get serverPresetProd => 'Production';

  @override
  String get serverPresetEmulator => 'Emulator';

  @override
  String get serverPresetCustom => 'Or type another address:';

  @override
  String get posPanelVersion => 'App version';

  @override
  String get printerMenu => 'Receipt printer';

  @override
  String get printerTitle => 'Receipt printer (Bluetooth)';

  @override
  String get printerHint =>
      'Pair the printer first in Android Settings > Bluetooth, then pick it here. These settings apply to this phone only.';

  @override
  String get printerRefresh => 'Reload list';

  @override
  String get printerNonePaired =>
      'No paired Bluetooth devices yet. Pair the printer in Android Settings, then reload.';

  @override
  String get printerRename => 'Rename display name';

  @override
  String get printerPaper => 'Paper width';

  @override
  String get printerPaper58 => '58 mm';

  @override
  String get printerPaper80 => '80 mm';

  @override
  String get printerCut => 'Cut paper automatically';

  @override
  String get printerAuto => 'Print receipt automatically after payment';

  @override
  String get voiceKinds => 'Announce the amount for methods';

  @override
  String get printerTest => 'Test printer';

  @override
  String get printerTestSent => 'Test page sent.';

  @override
  String get printerNotConfigured =>
      'No printer selected. Pick a Bluetooth printer first.';

  @override
  String get printerPermissionDenied =>
      'Bluetooth permission denied. Allow ARUS to use Bluetooth in the app settings.';

  @override
  String get printerBluetoothOff =>
      'Bluetooth is off. Turn it on and try again.';

  @override
  String get printerConnectFailed =>
      'Could not connect to the printer. Make sure it is on and near the phone.';

  @override
  String get printerWriteFailed =>
      'Sending data to the printer failed. Check the printer and try again.';

  @override
  String get printReceipt => 'Print receipt';

  @override
  String get printReprint => 'Reprint';

  @override
  String get printPrinting => 'Printing…';

  @override
  String printFailed(String error) {
    return 'Receipt failed to print: $error';
  }

  @override
  String get receiptNo => 'No';

  @override
  String get receiptDate => 'Date';

  @override
  String get receiptCashier => 'Cashier';

  @override
  String get receiptMember => 'Member';

  @override
  String get receiptSalesperson => 'Sales';

  @override
  String receiptCopy(int n) {
    return '*** COPY #$n ***';
  }

  @override
  String get receiptVoid => '*** VOIDED ***';

  @override
  String get receiptSuperseded => '*** REPLACED BY REVISION ***';

  @override
  String get receiptEraPending => '*** CHECK WITH ERAPAY ***';

  @override
  String get receiptLineDiscount => 'Discount';

  @override
  String get receiptSubtotal => 'Subtotal';

  @override
  String get receiptDiscount => 'Discount';

  @override
  String receiptVoucher(String code) {
    return 'Coupon $code';
  }

  @override
  String receiptRedeem(int points) {
    return 'Redeem $points pts';
  }

  @override
  String receiptTaxStore(String pct) {
    return 'Store tax $pct%';
  }

  @override
  String receiptTaxGov(String pct) {
    return 'Tax $pct%';
  }

  @override
  String get receiptOtherCost => 'Other cost';

  @override
  String get receiptTotal => 'TOTAL';

  @override
  String get receiptSurcharge => 'Payment fee';

  @override
  String get receiptCharged => 'Amount charged';

  @override
  String get receiptReceivable => 'Credit';

  @override
  String get receiptDue => 'Due date';

  @override
  String get receiptChange => 'Change';

  @override
  String get receiptSaved => 'You saved';

  @override
  String get receiptPointsEarned => 'Points earned';

  @override
  String get receiptTestTitle => 'Printer test page';

  @override
  String get salesFrom => 'From';

  @override
  String get salesTo => 'To';

  @override
  String get salesPresetToday => 'Today';

  @override
  String get salesRangeInvalid => 'The end time must be after the start time.';

  @override
  String get salesRangeTooLong => 'The range can be at most 62 days.';

  @override
  String get salesPrintRecap => 'Print recap';

  @override
  String get salesMethodsTitle => 'Report by payment method';

  @override
  String salesMethodNotes(String count) {
    return '$count sales';
  }

  @override
  String get salesDrawerTitle => 'Should be on hand (physical check)';

  @override
  String get salesFlowsTitle => 'Other money through this cashier';

  @override
  String salesReturnsRow(String count) {
    return 'Returns ($count)';
  }

  @override
  String get salesNetTotal => 'Net sales after returns';

  @override
  String get salesCreditRow => 'Receivable';

  @override
  String get salesSurchargeRow => 'Method fee (customer)';

  @override
  String get flowReceivablePayment => 'Receivable payment';

  @override
  String get flowDepositTopup => 'Deposit top-up';

  @override
  String get flowDepositWithdraw => 'Deposit withdrawal';

  @override
  String get flowSaleReturn => 'Sales return refund';

  @override
  String get flowPayablePayment => 'Supplier payment';

  @override
  String get flowPurchaseReturn => 'Purchase return refund';

  @override
  String get flowSupplierCashout => 'Supplier credit cash-out';

  @override
  String get flowReservationDeposit => 'Reservation deposits received';

  @override
  String get flowReservationRefund => 'Reservation deposits refunded';

  @override
  String get recapTitle => 'SALES RECAP';

  @override
  String get recapCashier => 'Cashier';

  @override
  String get recapPeriod => 'Period';

  @override
  String get recapCount => 'Sales count';

  @override
  String get recapVoided => 'Voided';

  @override
  String get recapRevenue => 'REVENUE';

  @override
  String get recapByMethod => 'Sales by method';

  @override
  String get itemAddTooltip => 'Add item';

  @override
  String get itemAddTitle => 'Add a new item';

  @override
  String get itemName => 'Item name';

  @override
  String get itemSellPrice => 'Selling price';

  @override
  String get itemCost => 'Cost price';

  @override
  String get itemUnit => 'Unit';

  @override
  String get itemCategory => 'Category (optional)';

  @override
  String get itemCategoryNone => 'No category';

  @override
  String get itemAddUnit => 'Add unit';

  @override
  String get itemAddCategory => 'Add category';

  @override
  String get itemMasterName => 'Name';

  @override
  String get itemBarcode => 'Barcode (optional)';

  @override
  String get itemKind => 'Type';

  @override
  String get itemKindGoods => 'Goods';

  @override
  String get itemKindService => 'Service';

  @override
  String get itemInitialStock => 'Opening stock (optional)';

  @override
  String get itemAllowNegative => 'Allow negative stock';

  @override
  String get itemAllowNegativeHint =>
      'The item can be sold even before stock is entered; stock goes negative until a purchase is recorded.';

  @override
  String get itemStockHint =>
      'Without opening stock or negative stock, the item cannot be sold until stock is added.';

  @override
  String get itemServiceHint => 'Services do not use stock.';

  @override
  String itemSaved(String name) {
    return '$name added';
  }

  @override
  String get itemRequired => 'Required';

  @override
  String get itemInvalidNumber => 'Invalid number';

  @override
  String get itemNoUnits => 'No units yet. Add a unit on the web first.';

  @override
  String get itemScanBarcode => 'Scan barcode';

  @override
  String get itemScanned => 'Barcode read';

  @override
  String get itemLoadFailed => 'Could not load units/categories.';

  @override
  String get reportToday => 'Today';

  @override
  String get report7Days => '7 days';

  @override
  String get reportThisMonth => 'This month';

  @override
  String get reportLastMonth => 'Last month';

  @override
  String get reportCustom => 'Pick dates';

  @override
  String get reportAllOutlets => 'All branches';

  @override
  String get reportEmpty => 'No sales in this range.';

  @override
  String get menuItems => 'Items';

  @override
  String get menuSales => 'Reports';

  @override
  String get reportItems => 'Item reports';

  @override
  String get reportSales => 'Sales reports';

  @override
  String get reportPerInvoice => 'Sales by invoice';

  @override
  String get reportTopItems => 'Best-selling items';

  @override
  String get reportSalesDetail => 'Sales detail';

  @override
  String get reportByDate => 'By date';

  @override
  String get reportInvoiceDetail => 'Invoice detail';

  @override
  String get reportCashiers => 'By cashier';

  @override
  String get reportCustomers => 'Customer sales';

  @override
  String get reportCustomerInvoices => 'Customer invoices';

  @override
  String get reportExpected => 'Expected';

  @override
  String get reportCounted => 'Counted';

  @override
  String get reportDiff => 'Difference';

  @override
  String reportInvoiceCount(String count) {
    return '$count invoices';
  }

  @override
  String get reportComingSoon => 'Coming soon.';

  @override
  String get reportLoadMore => 'Load more';

  @override
  String get menuAll => 'All menus';

  @override
  String get menuPurchases => 'Purchases';

  @override
  String get itemsTitle => 'Items';

  @override
  String get itemsSearch => 'Search name, code, or barcode';

  @override
  String get itemsEmpty => 'No items yet.';

  @override
  String get itemsTabActive => 'Active';

  @override
  String get itemsTabArchived => 'Archived';

  @override
  String get itemsEdit => 'Edit item';

  @override
  String get itemsArchive => 'Archive';

  @override
  String get itemsRestore => 'Restore';

  @override
  String itemsArchiveAsk(String name) {
    return 'Archive $name? It will not appear at the register; transaction history stays intact.';
  }

  @override
  String itemsArchived(String name) {
    return '$name archived';
  }

  @override
  String itemsRestored(String name) {
    return '$name restored';
  }

  @override
  String itemsUpdated(String name) {
    return '$name updated';
  }

  @override
  String itemsStock(String qty) {
    return 'Stock $qty';
  }

  @override
  String get itemsEditTitle => 'Edit item';

  @override
  String get itemsCostNote => 'Cost price changes through purchases, not here.';

  @override
  String get itemsArchivedHint =>
      'Showing at most 30 archived items; narrow down with search.';

  @override
  String get commonCancel => 'Cancel';

  @override
  String get commonSave => 'Save';

  @override
  String get commonRetry => 'Retry';

  @override
  String get purTitle => 'Purchases';

  @override
  String get purAdd => 'New purchase';

  @override
  String get purCashNote =>
      'Purchases from the phone are always cash and add stock right away.';

  @override
  String get purSupplier => 'Supplier';

  @override
  String get purPickSupplier => 'Choose supplier';

  @override
  String get purSearchSupplier => 'Search suppliers';

  @override
  String get purNoSupplier => 'No supplier found.';

  @override
  String get purAddSupplier => 'Add supplier';

  @override
  String get purSupplierName => 'Supplier name';

  @override
  String get purDate => 'Date';

  @override
  String get purInvoiceNo => 'Supplier invoice no. (optional)';

  @override
  String get purNote => 'Note (optional)';

  @override
  String get purLines => 'Items purchased';

  @override
  String get purAddItem => 'Add item';

  @override
  String get purSearchItem => 'Search items';

  @override
  String get purQty => 'Qty';

  @override
  String get purPrice => 'Buy price';

  @override
  String get purSubtotal => 'Subtotal';

  @override
  String get purTax => 'Tax';

  @override
  String get purOtherCost => 'Other costs';

  @override
  String get purTotal => 'Cash total';

  @override
  String get purSave => 'Save purchase';

  @override
  String purSaved(String doc) {
    return 'Purchase $doc saved, stock increased';
  }

  @override
  String get purNoLines => 'Add at least one item.';

  @override
  String get purNeedSupplier => 'Choose a supplier first.';

  @override
  String get purBadLine =>
      'Quantity must be above 0 and price cannot be empty.';

  @override
  String get purEmpty => 'No purchases in this range.';

  @override
  String purSummary(String count, String total) {
    return '$count purchases, $total';
  }

  @override
  String get purRange30 => '30 days';

  @override
  String get purDetailTitle => 'Purchase detail';

  @override
  String get purEdit => 'Edit';

  @override
  String get purEditTitle => 'Edit purchase';

  @override
  String get purVoid => 'Void';

  @override
  String purVoidAsk(String doc) {
    return 'Void purchase $doc? Stock will be reduced again.';
  }

  @override
  String get purReason => 'Reason (at least 3 characters)';

  @override
  String get purVoided => 'Purchase voided';

  @override
  String get purEdited => 'Purchase updated';

  @override
  String get purStatusVoid => 'VOID';

  @override
  String get purStatusRevised => 'REVISED';

  @override
  String purVoidReason(String reason) {
    return 'Void reason: $reason';
  }

  @override
  String purBy(String name) {
    return 'Recorded by $name';
  }

  @override
  String get errorPurchaseNotEditable =>
      'This purchase can no longer be changed (voided or replaced by a revision).';

  @override
  String get errorPurchaseHasReturns =>
      'This purchase has returns; cancel the return first.';

  @override
  String get errorItemUnavailable => 'The item is not available for purchase.';

  @override
  String get errorCodeTaken => 'The item code is already used.';

  @override
  String get errorEditWindowClosed => 'The edit window has closed.';

  @override
  String get errorPlanTxLimit =>
      'The daily transaction limit of your plan has been reached. Upgrade under Subscription to raise it.';

  @override
  String get errorPlanItemLimit =>
      'The active item limit of your plan has been reached. Archive unused items or upgrade under Subscription.';

  @override
  String get errorPlanUserLimit =>
      'The user limit of your plan has been reached. Upgrade under Subscription or deactivate another user.';

  @override
  String get errorStockReverse =>
      'Not enough stock to reverse this purchase (part of it has been sold).';

  @override
  String get menuSettlement => 'Settlement';

  @override
  String get setTitle => 'EraPay settlement';

  @override
  String get setCheck => 'Check';

  @override
  String get setChecking => 'Checking with EraPay...';

  @override
  String get setArus => 'ARUS MONEY';

  @override
  String get setEra => 'ERAPAY MONEY';

  @override
  String get setArusHint => 'QRIS on active sales';

  @override
  String get setEraHint => 'Invoices paid at EraPay';

  @override
  String get setMatchedAll => 'Matched: ARUS money equals EraPay money.';

  @override
  String setDiffMore(String amount) {
    return 'Difference $amount: money paid at EraPay is not recorded in an active sale.';
  }

  @override
  String setDiffLess(String amount) {
    return 'Difference $amount: some QRIS sales are not paid at EraPay.';
  }

  @override
  String setCount(String count) {
    return '$count transactions';
  }

  @override
  String get setFilterAll => 'All';

  @override
  String get setFilterAttention => 'Needs attention';

  @override
  String get setFilterWaiting => 'Waiting';

  @override
  String get setFilterMatched => 'Matched';

  @override
  String get setColArus => 'ARUS';

  @override
  String get setColEra => 'ERAPAY';

  @override
  String get setStatusLabel => 'Status';

  @override
  String get setIdLabel => 'EraPay ID';

  @override
  String get setIdCopied => 'ID copied';

  @override
  String get setNoId => 'No ID yet';

  @override
  String get setStateMatched => 'Matched';

  @override
  String get setStateMatchedSub => 'Paid at EraPay and recorded in a sale';

  @override
  String get setStateWaiting => 'Waiting';

  @override
  String get setStateWaitingSub => 'EraPay has not decided yet (QR not paid)';

  @override
  String get setStateOrphan => 'Not recorded';

  @override
  String get setStateOrphanSub => 'Paid at EraPay but no sale was saved';

  @override
  String get setStateRefund => 'Needs refund';

  @override
  String get setStateRefundSub => 'Sale voided, money is still at EraPay';

  @override
  String get setStateUnpaid => 'Unpaid';

  @override
  String get setStateUnpaidSub => 'Sale exists but EraPay failed or expired';

  @override
  String get setStateClosed => 'Not paid';

  @override
  String get setStateClosedSub => 'Invoice failed or expired, no money moved';

  @override
  String get setEraSucceeded => 'Paid';

  @override
  String get setEraPending => 'Pending';

  @override
  String get setEraFailed => 'Failed';

  @override
  String get setEraExpired => 'Expired';

  @override
  String get setEraCancelled => 'Cancelled';

  @override
  String get setEraUnknown => 'Unknown';

  @override
  String get setNotConfigured =>
      'EraPay is not set up for this store. Add the API key under Payment Methods (web).';

  @override
  String get setEmpty => 'No EraPay QRIS transactions in this range.';

  @override
  String setRefreshed(String count) {
    return 'Statuses updated from EraPay: $count';
  }

  @override
  String get setTruncated =>
      'List cut to the latest 300 transactions; narrow the date range.';

  @override
  String get setNote =>
      'EraPay money = invoices marked paid at EraPay. Payout to your bank follows EraPay schedule and is not available here yet.';

  @override
  String get loginOrEmail => 'or sign in with email';

  @override
  String get loginGoogle => 'Sign in with Google';

  @override
  String get googleCancelled => 'Google sign-in was cancelled.';

  @override
  String get googleFailed => 'Could not sign in with Google. Please try again.';

  @override
  String get mfaTitle => 'Two-step verification';

  @override
  String get mfaIntro =>
      'Enter the 6-digit code from your authenticator app, or one of your recovery codes.';

  @override
  String get mfaCode => 'Verification code';

  @override
  String get mfaSubmit => 'Verify';

  @override
  String get mfaCancel => 'Cancel';

  @override
  String get errorMfaCodeInvalid => 'Incorrect verification code.';

  @override
  String get errorMfaTokenInvalid =>
      'Verification session expired. Please sign in again.';

  @override
  String errorMfaCodeInvalidLeft(int count) {
    return 'Incorrect verification code. $count attempts left before a temporary lock.';
  }

  @override
  String get googleRegTitle => 'Sign up with Google';

  @override
  String get googleRegIntro =>
      'Complete your business details to create an ARUS account.';

  @override
  String get googleRegBusiness => 'Business name';

  @override
  String get googleRegOutlet => 'Outlet name';

  @override
  String get googleRegPhone => 'Phone number';

  @override
  String get googleRegTerms =>
      'I agree to the Terms of Service and Privacy Policy';

  @override
  String get googleRegSubmit => 'Sign up';

  @override
  String get googleRegRequired => 'Required.';

  @override
  String get googleRegTermsRequired => 'You must accept the terms.';

  @override
  String get errorGoogleNotRegistered =>
      'This Google account is not registered yet.';

  @override
  String get errorGoogleInvalidToken =>
      'Google verification failed or expired. Please try again.';

  @override
  String get errorGoogleEmailUnverified =>
      'Your Google account email is not verified.';

  @override
  String get errorGoogleLinked =>
      'This account is already linked to another Google account.';

  @override
  String get errorGoogleDisabled => 'Sign-in with Google is not enabled.';

  @override
  String get errorEmailTaken =>
      'This email is already registered. Please sign in.';

  @override
  String get loginEraya => 'Sign in with Eraya';

  @override
  String get erayaCancelled => 'Eraya sign-in was cancelled.';

  @override
  String get erayaFailed => 'Could not sign in with Eraya. Please try again.';

  @override
  String get erayaRegTitle => 'Sign up with Eraya';

  @override
  String get errorErayaNotRegistered =>
      'This Eraya account is not registered yet.';

  @override
  String get errorErayaInvalidToken =>
      'Eraya verification failed or expired. Please try again.';

  @override
  String get errorErayaEmailUnverified =>
      'Your Eraya account email is not verified.';

  @override
  String get errorErayaLinked =>
      'This account is already linked to another Eraya account.';

  @override
  String get errorErayaDisabled => 'Sign-in with Eraya is not enabled.';

  @override
  String get halloArusEmpty =>
      'Ask anything about your business: sales, stock, purchases.';

  @override
  String get halloArusHint => 'type a question…';

  @override
  String get halloArusThinking => 'processing';

  @override
  String get itemsPhoto => 'Item photo';

  @override
  String get itemsPhotoCamera => 'Take photo';

  @override
  String get itemsPhotoGallery => 'Choose from gallery';

  @override
  String itemsPhotoSaved(String name) {
    return 'Photo of $name saved';
  }

  @override
  String get itemsPhotoFailed => 'Photo upload failed';

  @override
  String get settingsTooltip => 'Settings';

  @override
  String get settingsTitle => 'Settings';

  @override
  String get settingsLanguage => 'Language';

  @override
  String get settingsTextSize => 'Text size';

  @override
  String get settingsTheme => 'Appearance';

  @override
  String get settingsUpdateHint => 'Check for the latest app version';

  @override
  String get modeTooltip => 'Mode';

  @override
  String get modeTitle => 'Work mode';

  @override
  String get modeSalesName => 'Sales Mode';

  @override
  String get modeSalesDesc =>
      'Focus on selling: new items automatically allow negative stock and the remaining stock is hidden at the cashier.';

  @override
  String get modeStockName => 'Inventory Mode';

  @override
  String get modeStockDesc =>
      'Focus on stock: stock is kept from going negative and the remaining stock is shown at the cashier.';

  @override
  String get itemsPhotoAdd => 'Add photo';

  @override
  String get itemsPhotoReplace => 'Replace photo';

  @override
  String get itemsPhotoDelete => 'Delete photo';

  @override
  String get itemsPhotoMain => 'Set as main';

  @override
  String get itemsPhotoMainBadge => 'Main';

  @override
  String itemsPhotoDeleteAsk(String name) {
    return 'Delete this photo from $name?';
  }

  @override
  String get itemsPhotoDeleted => 'Photo deleted';

  @override
  String get itemsPhotoLimit => 'Maximum 5 photos per item';

  @override
  String get itemsPhotoEmpty => 'No photos yet';

  @override
  String get commonDone => 'Done';

  @override
  String get opnameTitle => 'Quick Stock Count';

  @override
  String get opnameHint =>
      'Enter the physical shelf stock. Leave uncounted items blank.';

  @override
  String get opnameSave => 'Save count';

  @override
  String opnameSystem(String qty, String unit) {
    return 'System stock: $qty $unit';
  }

  @override
  String opnameDone(int n) {
    return '$n items adjusted';
  }

  @override
  String get outboxTitle => 'Transactions waiting to sync';

  @override
  String get notifTitle => 'Notifications';

  @override
  String get notifEmpty => 'No notifications yet.';

  @override
  String get notifClear => 'Clear all';

  @override
  String get notifMarkRead => 'Mark as read';

  @override
  String get notifRead => 'Read';

  @override
  String get notifDelete => 'Delete';

  @override
  String get outboxSendNow => 'Send now';

  @override
  String get outboxRetry => 'Retry sending';

  @override
  String get outboxDelete => 'Delete';

  @override
  String outboxRejected(String code) {
    return 'Rejected by server ($code) — needs review';
  }

  @override
  String get outboxSavedOffline =>
      'Saved OFFLINE. It will be sent automatically when the network is back; the official receipt number follows.';

  @override
  String get errorOutboxPending =>
      'Some offline transactions have not been sent yet. Connect to the internet and wait for sync to finish before closing the shift.';

  @override
  String get payCloseTitle => 'Close payment screen?';

  @override
  String get payCloseBody =>
      'A QRIS code was created and is waiting for payment. You can reopen it: the same QR is reused as long as the amount is the same.';

  @override
  String get payCloseStay => 'Stay here';

  @override
  String get payCloseLeave => 'Close';

  @override
  String get payCloseTooltip => 'Close';

  @override
  String get eraCheckStatus => 'Check status';

  @override
  String get eraCheckStillPending =>
      'EraPay has not confirmed this payment yet. Try again shortly.';

  @override
  String get eraCheckPaid => 'Paid in EraPay';

  @override
  String get eraCheckVoided => 'Not paid in EraPay: sale voided';

  @override
  String get payCancelTx => 'Cancel transaction';

  @override
  String get payCancelTitle => 'Cancel transaction?';

  @override
  String get payCancelBody =>
      'The cart will be cleared and this QRIS abandoned. If the customer already paid, check EraPay first. Enter the approver PIN to continue.';

  @override
  String get payCancelConfirm => 'Cancel & clear';

  @override
  String get itemsOpname => 'Stock Opname';

  @override
  String get serverProdDesc => 'The main server for everyday use.';

  @override
  String get serverEmuDesc =>
      'Development server on your computer, for testing only.';

  @override
  String get serverCustomTitle => 'Other address';

  @override
  String get serverCustomDesc =>
      'Type your own server address, e.g. your computer\'s IP on the same network.';

  @override
  String get serverSecure => 'HTTPS · encrypted';

  @override
  String get serverInsecure => 'HTTP · not encrypted';

  @override
  String get serverTest => 'Test connection';

  @override
  String get serverTesting => 'Testing…';

  @override
  String serverOk(int ms) {
    return 'Connected · $ms ms';
  }

  @override
  String get serverFail => 'Cannot connect to this address';

  @override
  String get qrisTokoTitle => 'Store QRIS';

  @override
  String get qrisTokoNone => 'No QRIS saved yet';

  @override
  String get qrisTokoHint =>
      'This QRIS decides which account customers\' money goes to (QRISGate). Only replace it with your own store\'s static QRIS.';

  @override
  String get qrisTokoScan => 'Scan new QRIS';

  @override
  String get qrisTokoPaste => 'Paste QRIS text';

  @override
  String get qrisTokoPasteTitle => 'Paste QRIS text';

  @override
  String get qrisTokoPasteHint => 'Static QRIS text (starts with 000201…)';

  @override
  String get qrisTokoConfirmTitle => 'Replace the store QRIS?';

  @override
  String get qrisTokoConfirmBody =>
      'The next QRIS payments will go to the account on the new QRIS. Make sure it is your store\'s QRIS.';

  @override
  String get qrisTokoConfirmYes => 'Replace QRIS';

  @override
  String get qrisTokoSaved => 'Store QRIS updated';

  @override
  String get errorQrisInvalid =>
      'Invalid QRIS. Use the complete static store QRIS, without an amount.';

  @override
  String get qrisTokoUpload => 'Upload QRIS image';

  @override
  String get qrisTokoUploadFail =>
      'No QRIS could be read from the image. Pick a clear, complete photo or screenshot of the QRIS.';

  @override
  String get qrisTokoUploadedLabel => 'Image you uploaded';

  @override
  String get qrisTokoSavedLabel => 'QRIS now saved on the server';

  @override
  String get listenerTitle => 'EraPay Listener';

  @override
  String get listenerSubtitle =>
      'Install or open it; settings are filled in automatically';

  @override
  String get listenerNotInstalled =>
      'EraPay Listener is not installed. Download it from the EraPay dashboard (Integrations).';

  @override
  String get listenerActive => 'Listener active';

  @override
  String listenerStale(int minutes) {
    return 'Listener not detected for $minutes min. Open the Listener app on the store phone.';
  }

  @override
  String get listenerDownload => 'Download EraPay Listener';

  @override
  String get updateWaitingWifi => 'Waiting for Wi-Fi to download the update…';

  @override
  String get updateUseData => 'Download using mobile data';

  @override
  String get settingsUpdateWifiOnly => 'Download updates over Wi-Fi only';

  @override
  String get settingsUpdateWifiOnlyHint =>
      'Turn off to let updates download automatically over mobile data.';

  @override
  String get profileTitle => 'Profile';

  @override
  String get profileInfo => 'Information';

  @override
  String get profileName => 'Full name';

  @override
  String get profileEmail => 'Email';

  @override
  String get profileEmailHint => 'Email cannot be changed.';

  @override
  String get profilePhone => 'Phone number';

  @override
  String get profileJob => 'Job title';

  @override
  String get profileLocation => 'Location';

  @override
  String get profileBio => 'About me';

  @override
  String get profileSaved => 'Profile saved.';

  @override
  String get profileNameRequired => 'Name is required.';

  @override
  String get profileSecurity => 'Password';

  @override
  String get profilePwCurrent => 'Current password';

  @override
  String get profilePwNew => 'New password';

  @override
  String get profilePwConfirm => 'Repeat new password';

  @override
  String get profilePwChange => 'Change password';

  @override
  String get profilePwHint =>
      'At least 10 characters with letters and numbers. After changing, all devices are signed out.';

  @override
  String get profilePwWeak =>
      'Password too weak: at least 10 characters with letters and numbers.';

  @override
  String get profilePwMismatch => 'New passwords do not match.';

  @override
  String get profilePwWrong => 'Current password is wrong.';

  @override
  String get profilePwDone => 'Password changed. Please sign in again.';

  @override
  String get profilePinTitle => 'Approver PIN';

  @override
  String get profilePinNote =>
      '6-digit PIN to approve sensitive actions at the cashier (price override, void, outlet switch).';

  @override
  String get profilePinSet => 'PIN is set.';

  @override
  String get profilePinUnset => 'PIN is not set.';

  @override
  String get profilePinPassword => 'Account password (confirm)';

  @override
  String get profilePin => 'New PIN (6 digits)';

  @override
  String get profilePin2 => 'Repeat PIN';

  @override
  String get profilePinSave => 'Save PIN';

  @override
  String get profilePinSaved => 'PIN saved.';

  @override
  String get profilePinMismatch => 'PINs do not match.';

  @override
  String get profilePinFormat => 'PIN must be 6 digits.';

  @override
  String get profilePinWeak =>
      'PIN too easy to guess (repeated or sequential digits).';

  @override
  String get reportFilter => 'Advanced filter';

  @override
  String get reportFilterReset => 'Reset filters';

  @override
  String get reportStatusAll => 'All';

  @override
  String get reportStatusCompleted => 'Completed';

  @override
  String get reportCategory => 'Category';

  @override
  String get reportSearch => 'Search (Enter)';

  @override
  String get reportSumSales => 'Invoices';

  @override
  String get reportSumCustomers => 'Customers';

  @override
  String get reportSumItems => 'Items';

  @override
  String get reportSumVoid => 'Voided';

  @override
  String get reportSumPaid => 'Paid';

  @override
  String get reportSumGrandTotal => 'Total sales';

  @override
  String get saleBtnPrint => 'Print';

  @override
  String get saleBtnVoid => 'Void';

  @override
  String get reportCustomRange => 'Custom dates';

  @override
  String get setConfirm => 'Confirm success';

  @override
  String get setConfirmTitle => 'Confirm payment succeeded?';

  @override
  String get setConfirmBody =>
      'The sale is marked paid manually without waiting for EraPay. Needs an approver PIN and is recorded in the audit log.';

  @override
  String get setConfirmDo => 'Confirm';

  @override
  String get setConfirmed => 'Sale marked as paid.';

  @override
  String get setChecked => 'Status refreshed from EraPay.';

  @override
  String get fnbDineIn => 'Dine in';

  @override
  String get fnbTakeaway => 'Takeaway';

  @override
  String get fnbService => 'Service type';

  @override
  String fnbServiceCharge(String pct) {
    return 'Service $pct%';
  }

  @override
  String get fnbSoldOut => 'This menu item is sold out.';

  @override
  String optionRequired(int n) {
    return 'Required, choose $n';
  }

  @override
  String optionOptional(int n) {
    return 'Optional, up to $n';
  }

  @override
  String get optionSoldOut => 'All choices are sold out.';

  @override
  String get lineNote => 'Item note';

  @override
  String get lineNoteHint => 'Note, e.g. no sugar';

  @override
  String get outboxServiceWaived =>
      'The service charge is not applied while offline. Charge the total above.';

  @override
  String receiptQueue(int no) {
    return 'Order $no';
  }

  @override
  String get errorOrderClosed =>
      'This order has already been paid, cancelled or merged.';

  @override
  String get errorOrderChanged =>
      'This order has just changed. Check its items, then try again.';

  @override
  String get errorOrderPartlyPaid =>
      'This order is partly paid, so it cannot be merged or cancelled as a whole.';

  @override
  String get errorOrderLinePaid =>
      'This item is partly or fully paid, so it cannot be cancelled.';

  @override
  String get errorTableOccupied => 'This table is in use by an unpaid order.';

  @override
  String get errorTableUnavailable =>
      'This table was not found or has been archived.';

  @override
  String get errorFnbDisabled =>
      'Restaurant Mode is not active in this outlet.';

  @override
  String get errorOptionRequired =>
      'The menu options are incomplete or too many. Remove that line and add it again.';

  @override
  String get errorOptionUnavailable =>
      'A menu option is sold out or has changed. Remove that line and add it again.';

  @override
  String get waiterTitle => 'Waiter Mode';

  @override
  String waiterSend(int n) {
    return 'Send to Kitchen ($n)';
  }

  @override
  String get waiterSending => 'Sending…';

  @override
  String get waiterResend => 'Send again';

  @override
  String waiterSent(String order) {
    return '$order sent to the kitchen.';
  }

  @override
  String get waiterUnsent =>
      'NOT SENT YET. The kitchen may not have this order. Tap Send again; it will not be recorded twice.';

  @override
  String get waiterUnsentList => 'Not sent to the kitchen';

  @override
  String waiterUnsentCount(int n) {
    return '$n items not sent';
  }

  @override
  String get waiterStale => 'No connection. This screen may be out of date.';

  @override
  String get waiterDiscard => 'Discard unsent items';

  @override
  String get waiterDiscardAsk =>
      'These items are removed from this phone. If they were already sent, the kitchen may have them. Check the order list.';

  @override
  String get waiterTabMenu => 'Menu';

  @override
  String get waiterTabOrder => 'Order';

  @override
  String get waiterNewItems => 'New items';

  @override
  String get waiterEstimate => 'New items (estimate)';

  @override
  String get waiterOrdered => 'Already ordered';

  @override
  String get waiterEmpty => 'No items yet. Pick from the Menu tab.';

  @override
  String get waiterGuest => 'Guest name (optional)';

  @override
  String get waiterTables => 'Tables';

  @override
  String get waiterOtherOrders => 'Orders without a table';

  @override
  String get waiterNoTables => 'This outlet has no tables yet.';

  @override
  String get waiterFree => 'Free';

  @override
  String get waiterTotal => 'Order total';

  @override
  String get waiterPaid => 'Paid';

  @override
  String get waiterDeposit => 'Reservation deposit';

  @override
  String get waiterRemaining => 'Remaining';

  @override
  String get waiterMove => 'Move table';

  @override
  String get waiterMoveHint => 'Choose a free table.';

  @override
  String waiterMoved(String table) {
    return 'Moved to $table.';
  }

  @override
  String get waiterMerge => 'Merge orders';

  @override
  String get waiterMergeHint =>
      'Choose the order to merge into. All items move there.';

  @override
  String waiterMergeAsk(String from, String into) {
    return 'Merge $from into $into? Merged orders cannot be separated again.';
  }

  @override
  String get waiterMergeEmpty => 'There is no other order to merge into.';

  @override
  String waiterMerged(String into) {
    return 'Merged into $into.';
  }

  @override
  String get waiterUnsentFirst => 'Send the new items first.';

  @override
  String waiterCancelItem(String name) {
    return 'Cancel $name';
  }

  @override
  String get waiterCancelHint =>
      'The full quantity of this item leaves the bill and the kitchen is told.';

  @override
  String waiterCancelledBy(String by, String approver) {
    return '$by, approved by $approver';
  }

  @override
  String waiterReady(int n) {
    return 'Ready to serve ($n)';
  }

  @override
  String waiterNowReady(String order, String items) {
    return 'Ready to serve: $order ($items)';
  }

  @override
  String get waiterServed => 'Served';

  @override
  String get waiterStatusNew => 'New';

  @override
  String get waiterStatusCooking => 'Cooking';

  @override
  String get waiterStatusReady => 'Ready';
}
