import type { Messages } from '../../types.ts';

const consignment: Messages['consignment'] = {
  owners: {
    docTitle: 'Goods Owners | ACIRABA',
    title: 'Goods Owners',
    subtitle: 'Owners of consigned goods. Sales of their goods become an amount the store owes the owner, minus the store commission. Not a login account.',
    add: 'Add Owner',
    edit: 'Edit Owner',
    search: 'Search name…',
    phone: 'Phone',
    note: 'Notes',
    commission: 'Store commission (%)',
    commissionHint: "The store's share of the selling price (0–100). Enter 0 if the owner keeps all proceeds."
  },
  field: {
    owner: 'Goods owner',
    ownerHint: "Leave empty if the store owns the item."
  },
  report: {
    docTitle: 'Consignment | ACIRABA',
    title: 'Consignment',
    subtitle: 'Consigned goods sales and what the store owes each goods owner.',
    period: 'Period',
    owner: 'Owner',
    gross: 'Sales',
    commission: 'Store commission',
    share: "Owner's share",
    returned: 'Returns',
    paid: 'Paid out',
    balance: 'Amount owed',
    total: 'Total',
    pay: 'Pay out',
    history: 'History',
    empty: 'No goods owners yet. Add them first under Goods Owners.',
    balanceHint: 'Amount owed = what the store still has to pay the owner right now (all time), not just the period.',
    owners: 'Manage owners'
  },
  payout: {
    title: 'Payout to {name}',
    balance: 'Amount owed',
    amount: 'Amount',
    all: 'Full balance',
    method: 'Payment method',
    ref: 'Reference no.',
    refHint: 'Required for non-cash methods (e.g. transfer number).',
    note: 'Notes',
    submit: 'Record payout',
    saving: 'Saving…',
    done: 'Payout {doc} recorded.',
    historyTitle: 'Payout history: {name}',
    docNo: 'Document no.',
    date: 'Date',
    none: 'No payouts yet.',
    more: 'Load more'
  }
};

export default consignment;
