export default {
  docTitle: 'Prescriptions | ACIRABA',
  title: 'Prescription Inbox',
  subtitle: 'Prescriptions pushed from SIMRS once sent by the doctor, waiting to be dispensed or rejected.',
  tabs: { menunggu: 'Waiting', diserahkan: 'Dispensed', ditolak: 'Rejected' },
  class: { rawat_inap: 'Inpatient', igd: 'ER', rawat_jalan: 'Outpatient' },
  table: { patient: 'Patient', doctor: 'Doctor', class: 'Class', depot: 'Depot', drugs: 'Drugs', time: 'Received', actions: 'Actions' },
  submit: 'Dispense',
  reject: 'Reject',
  confirmSubmit: 'Dispense prescription for {patient}? Stock will be deducted from the {bucket} depot immediately.',
  confirmReject: 'Reject prescription for {patient}? Stock will not be touched.',
  rejectReasonLabel: 'Rejection reason (optional)',
  submitDone: 'Prescription for {patient} dispensed ({doc}).',
  rejectDone: 'Prescription for {patient} rejected.',
  empty: 'No prescriptions in this queue.',
  loadFailed: 'Failed to load the prescription queue:',
  live: 'Live',
  offline: 'Disconnected'
};
