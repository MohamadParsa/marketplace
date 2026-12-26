import { AddressMap } from "./address-map";
import { useEffect, useId, useMemo, useState } from "react";
import type {
  Address,
  CustomerInfo,
  Province,
} from "../../../packages/commerce-client/types";
import { ToggleSwitch } from "./toggle-switch";
import { call, useCommerce } from "./commerce";
import { BusyRegion } from "./busy-region";

export function AddressEditor({
  initial,
  geography,
  busy,
  error,
  onSave,
  allowOtherRecipient = false,
}: {
  allowOtherRecipient?: boolean;
  initial: Address;
  geography: Province[];
  busy: boolean;
  error: string;
  onSave: (address: Address) => void;
}) {
  const { token, profile, refreshProfile } = useCommerce();
  const [draft, setDraft] = useState<Address>(() => ({
    ...initial,
    recipient_self: initial.recipient_self ?? !initial.id,
  }));
  const [selfProfile, setSelfProfile] = useState<CustomerInfo | null>(profile);
  useEffect(() => {
    setSelfProfile(profile);
  }, [profile]);
  const [profileNeeded, setProfileNeeded] = useState(false);
  const [destinationError, setDestinationError] = useState("");
  const [postalError, setPostalError] = useState(false);
  const fieldId = useId();
  const [profileBusy, setProfileBusy] = useState(false),
    [profileError, setProfileError] = useState("");
  const [profileName, setProfileName] = useState(
    profile?.name === "مشتری" ? "" : (profile?.name ?? ""),
  );
  const [nationalID, setNationalID] = useState(profile?.national_id ?? "");
  const ready =
    !!selfProfile?.name &&
    selfProfile.name !== "مشتری" &&
    !!selfProfile.national_id;
  const { provinces, provincesByCity } = useMemo(() => {
    const provinces = geography.filter((p) => p.active);
    const provincesByCity = new Map<string, Set<string>>();
    for (const province of provinces) {
      for (const city of province.cities) {
        if (!city.active) continue;
        const names = provincesByCity.get(city.name) ?? new Set<string>();
        names.add(province.name);
        provincesByCity.set(city.name, names);
      }
    }
    return { provinces, provincesByCity };
  }, [geography]);
  const province = provinces.find((p) => p.name === draft.province);
  const cities = province
    ? province.cities.filter((c) => c.active).map((c) => c.name)
    : [...provincesByCity.keys()];
  const cityValid = cities.includes(draft.city);
  function chooseProvince(nextProvince: string, filledCity: string) {
    setDestinationError("");
    setDraft((d) => {
      const currentCity = filledCity || d.city;
      return {
        ...d,
        province: nextProvince,
        city: !nextProvince || provincesByCity.get(currentCity)?.has(nextProvince) ? currentCity : "",
      };
    });
  }
  function chooseCity(nextCity: string, filledProvince: string) {
    setDestinationError("");
    setDraft((d) => {
      const matches = provincesByCity.get(nextCity);
      const inferredProvince = matches?.size === 1 ? [...matches][0] : "";
      return { ...d, city: nextCity, province: filledProvince || d.province || inferredProvince };
    });
  }
  const update = (key: keyof Address, value: string) =>
    setDraft((d) => ({ ...d, [key]: value }));
  const field = (
    key: keyof Address,
    label: string,
    required = false,
    maxLength = 100,
    numeric = false,
  ) => (
    <label
      className={
        "buy-field" +
        (["title", "full_address", "street", "postal_code"].includes(key)
          ? " address-field-wide"
          : "")
      }
      key={key}
    >
      {label}
      {required ? " *" : ""}
      {key === "street" ? (
        <textarea
          name={key}
          defaultValue={initial.street}
          required={required}
          maxLength={maxLength}
          rows={2}
          autoComplete="shipping street-address"
        />
      ) : (
        <input
          name={key}
          value={key === "postal_code" ? undefined : String(draft[key] ?? "")}
          defaultValue={key === "postal_code" ? initial.postal_code : undefined}
          required={required}
          maxLength={maxLength}
          inputMode={numeric ? "numeric" : undefined}
          dir={numeric ? "ltr" : undefined}
          autoComplete={key === "postal_code" ? "shipping postal-code" : undefined}
          aria-label={key === "postal_code" ? label : undefined}
          aria-invalid={key === "postal_code" && postalError ? true : undefined}
          aria-describedby={key === "postal_code" ? fieldId + "-postal" : undefined}
          onChange={event => {
            if (key === "postal_code") setPostalError(false);
            else update(key, event.target.value);
          }}
        />
      )}
      {key === "postal_code" && <small id={fieldId + "-postal"} className={postalError ? "address-field-error" : "buy-note"}
        role={postalError ? "alert" : undefined}>کد پستی را با ۱۰ رقم و بدون فاصله وارد کنید.</small>}
    </label>
  );
  return (
    <form
      className="address-editor"
      autoComplete="on"
      onSubmit={(e) => {
        e.preventDefault();
        // Native autofill may commit values to the DOM without a React change event.
        const addressFields = new FormData(e.currentTarget);
        const province = String(addressFields.get("province") ?? "");
        const city = String(addressFields.get("city") ?? "");
        const postalCode = String(addressFields.get("postal_code") ?? "").trim();
        if (!provincesByCity.get(city)?.has(province)) {
          setDestinationError("استان و شهر را از فهرست مقصدهای فعال انتخاب کنید.");
          return;
        }
        setDestinationError("");
        if (!/^[0-9۰-۹٠-٩]{10}$/.test(postalCode)) {
          setPostalError(true);
          const control = e.currentTarget.elements.namedItem("postal_code");
          if (control instanceof HTMLInputElement) control.focus();
          return;
        }
        if (draft.recipient_self && !ready) {
          setProfileNeeded(true);
          return;
        }
        const {
          id,
          version,
          title,
          full_address,
          house_number,
          unit,
          recipient_self,
          recipient_national_id,
          recipient,
          phone,
          latitude,
          longitude,
        } = draft;
        onSave({
          id,
          version,
          title,
          full_address,
          house_number,
          unit,
          recipient_self,
          recipient_national_id,
          recipient,
          phone,
          province,
          city,
          street: String(addressFields.get("street") ?? ""),
          postal_code: postalCode,
          latitude,
          longitude,
        });
      }}
    >
      <fieldset className="buy-fields" disabled={busy || profileBusy}>
        {field("title", "عنوان آدرس (مثلاً خانه)")}
        <AddressMap
          latitude={draft.latitude}
          longitude={draft.longitude}
          disabled={busy || profileBusy}
          onPick={(point) =>
            setDraft((d) => ({
              ...d,
              latitude: point?.lat,
              longitude: point?.lng,
            }))
          }
          onSuggestion={(suggestion) => {
            setDestinationError("");
            setDraft((d) => ({
              ...d,
              full_address: suggestion.full_address,
              ...(suggestion.geography_matched
                ? { province: suggestion.province, city: suggestion.city }
                : {}),
            }));
          }}
        />
        {field("full_address", "نشانی کامل قابل ویرایش", false, 1500)}
        <p className="buy-note address-field-wide">نشانی کامل اختیاری است؛ اگر خالی باشد از استان، شهر، خیابان، پلاک و واحد ساخته می‌شود. پلاک و واحد را در کنترل‌های جدا وارد کنید و در متن خیابان تکرار نکنید.</p>

        <label className="buy-field">
          استان *
          <select
            name="province"
            autoComplete="shipping address-level1"
            required
            value={province ? draft.province : ""}
            onChange={({ currentTarget }) => {
              const city = currentTarget.form?.elements.namedItem("city");
              chooseProvince(currentTarget.value, city instanceof HTMLSelectElement ? city.value : "");
            }}
          >
            <option value="">انتخاب استان</option>
            {provinces.map((p) => (
              <option key={p.id} value={p.name}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="buy-field">
          شهر *
          <select
            name="city"
            aria-invalid={destinationError ? true : undefined}
            aria-describedby={destinationError ? fieldId + "-city" : undefined}
            autoComplete="shipping address-level2"
            required
            disabled={!provinces.length}
            value={cityValid ? draft.city : ""}
            onChange={({ currentTarget }) => {
              const province = currentTarget.form?.elements.namedItem("province");
              chooseCity(currentTarget.value, province instanceof HTMLSelectElement ? province.value : "");
            }}
          >
            <option value="">انتخاب شهر</option>
            {cities.map((city) => (
              <option key={city} value={city}>
                {city}
              </option>
            ))}
          </select>
        </label>
        {destinationError && <p className="address-field-wide address-field-error" id={fieldId + "-city"} role="alert">{destinationError}</p>}
        {field("street", "آدرس (خیابان و کوچه)", true, 1000)}
        {field("house_number", "پلاک", true, 32)}
        {field("unit", "واحد", false, 32)}
        {field("postal_code", "کد پستی", true, 10, true)}
        {allowOtherRecipient && (
          <section className="address-recipient">
            <div className="buy-row">
              <ToggleSwitch
                checked={!!draft.recipient_self}
                label="تحویل‌گیرنده خودم هستم"
                onChange={(v) => {
                  setDraft((d) => ({ ...d, recipient_self: v }));
                  setProfileNeeded(false);
                }}
              />
              <b>تحویل‌گیرنده خودم هستم</b>
            </div>
            {!draft.recipient_self && (
              <div className="address-other-recipient">
                {field("recipient", "نام و نام خانوادگی گیرنده", true)}
                {field(
                  "recipient_national_id",
                  "کد ملی گیرنده",
                  true,
                  10,
                  true,
                )}
                {field("phone", "شماره موبایل گیرنده", true, 11, true)}
              </div>
            )}
          </section>
        )}
        {(profileNeeded || !selfProfile?.national_id) &&
          draft.recipient_self &&
          !ready && (
            <div className="address-profile-completion">
              <p>
                نام و نام خانوادگی و کد ملی را یک بار در پروفایل تکمیل کنید.
              </p>
              <label className="buy-field">
                نام و نام خانوادگی *
                <input
                  value={profileName}
                  onChange={(e) => setProfileName(e.target.value)}
                  maxLength={100}
                />
              </label>
              <label className="buy-field">
                کد ملی *
                <input
                  value={nationalID}
                  onChange={(e) => setNationalID(e.target.value)}
                  maxLength={10}
                  inputMode="numeric"
                  dir="ltr"
                />
              </label>
              <BusyRegion busy={profileBusy}>
                <button
                  type="button"
                  className="buy-secondary"
                  disabled={
                    profileBusy || !profileName.trim() || !nationalID.trim()
                  }
                  onClick={() => {
                    setProfileBusy(true);
                    setProfileError("");
                    void call(
                      "/storefront/account/profile",
                      token,
                      { name: profileName, national_id: nationalID },
                      "PATCH",
                    )
                      .then(() => refreshProfile())
                      .then(setSelfProfile)
                      .catch((e) => setProfileError((e as Error).message))
                      .finally(() => setProfileBusy(false));
                  }}
                >
                  ثبت اطلاعات در پروفایل
                </button>
              </BusyRegion>
              {profileError && (
                <p className="buy-alert" role="alert">
                  {profileError}
                </p>
              )}
            </div>
          )}
        {!geography.length && (
          <p className="buy-alert">فهرست استان و شهر هنوز تنظیم نشده است.</p>
        )}
        {error && (
          <p className="buy-alert" role="alert">
            {error}
          </p>
        )}
        <button className="buy-primary" disabled={!provinces.length}>
          ذخیره آدرس
        </button>
      </fieldset>
    </form>
  );
}
