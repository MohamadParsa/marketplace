import "./home-managed-sections.css";

const api = import.meta.env.VITE_API_BASE_URL ?? "";

export type ManagedBannerKind = "banner-single" | "banner-pair" | "banner-four-row" | "banner-four-grid";
export type ManagedBannerItem = { desktop_url: string; mobile_url: string; link: string };

export function ManagedBanners({ id, title, description, kind, banners }: {
  id: string;
  title: string;
  description: string;
  kind: ManagedBannerKind;
  banners: ManagedBannerItem[];
}) {
  return <section className="lh-managed-section" aria-labelledby={`section-${id}`}>
    <h2 id={`section-${id}`}>{title}</h2>
    <p className="lh-section-description">{description}</p>
    <div className={`lh-managed-banners lh-${kind}`}>
      {banners.map((banner, index) => <a key={index} href={banner.link}>
        <picture>
          <source media="(max-width: 767px)" srcSet={api + banner.mobile_url} />
          <img src={api + banner.desktop_url} alt={banners.length === 1 ? title : `${title}، بنر ${index + 1}`}
            loading="lazy" decoding="async" />
        </picture>
      </a>)}
    </div>
  </section>;
}
