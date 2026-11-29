// کد ثابت رسمی ارائه‌شده توسط مالک؛ با HTML ورودی کاربر جایگزین نشود.
const officialSealHTML = "<a referrerpolicy='origin' target='_blank' href='https://trustseal.enamad.ir/?id=8956907&Code=8BwBLo53PNSkIQuFOB35N4eM08cAluTa'><img referrerpolicy='origin' src='https://trustseal.enamad.ir/logo.aspx?id=8956907&Code=8BwBLo53PNSkIQuFOB35N4eM08cAluTa' alt='' style='cursor:pointer' code='8BwBLo53PNSkIQuFOB35N4eM08cAluTa'></a>";

export function EnamadSeal() {
  return (
    <div className="lh-footer-trust" role="group" aria-label="نماد اعتماد الکترونیکی چریوا">
      <h2>نماد اعتماد الکترونیکی</h2>
      <div
        className="lh-footer-trust-seal"
        dangerouslySetInnerHTML={{ __html: officialSealHTML }}
      />
    </div>
  );
}
