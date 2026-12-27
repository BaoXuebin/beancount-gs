import type { ComponentType } from 'react'
import { cn } from '@/lib/utils'

export type AccountIconComponent = ComponentType<{ className?: string }>

function makeBrandImage(src: string, alt: string, invertDark = false): AccountIconComponent {
  return function BrandImageIcon({ className }: { className?: string }) {
    return (
      <img
        src={src}
        alt={alt}
        aria-hidden
        draggable={false}
        className={cn(
          'inline-block shrink-0 rounded-[2px] object-contain',
          invertDark && 'dark:invert',
          className,
        )}
      />
    )
  }
}

// 支付平台与卡组织
export const AlipayIcon = makeBrandImage('/icons/brands/alipay.png', '支付宝')
export const WechatPayIcon = makeBrandImage('/icons/brands/wechat.png', '微信支付')
export const HuabeiIcon = makeBrandImage('/icons/brands/huabei.png', '花呗')
export const JDIcon = makeBrandImage('/icons/brands/jd.png', '京东')
export const QQIcon = makeBrandImage('/icons/brands/qq.svg', 'QQ')
export const PayPalIcon = makeBrandImage('/icons/brands/paypal.svg', 'PayPal')
export const ApplePayIcon = makeBrandImage('/icons/brands/applepay.svg', 'Apple Pay', true)
export const VisaIcon = makeBrandImage('/icons/brands/visa.svg', 'Visa')
export const MastercardIcon = makeBrandImage('/icons/brands/mastercard.svg', 'Mastercard')
export const AmexIcon = makeBrandImage('/icons/brands/americanexpress.svg', 'American Express')

// 国内主流银行
export const ICBCIcon = makeBrandImage('/icons/brands/icbc.png', '工商银行')
export const CMBIcon = makeBrandImage('/icons/brands/cmb.png', '招商银行')
export const CCBIcon = makeBrandImage('/icons/brands/ccb.png', '建设银行')
export const ABCIcon = makeBrandImage('/icons/brands/abc.png', '农业银行')
export const BOCIcon = makeBrandImage('/icons/brands/boc.png', '中国银行')
export const BOCOMIcon = makeBrandImage('/icons/brands/bocom.png', '交通银行')
export const PSBCIcon = makeBrandImage('/icons/brands/psbc.png', '邮储银行')
export const CIBIcon = makeBrandImage('/icons/brands/cib.png', '兴业银行')
export const SPDBIcon = makeBrandImage('/icons/brands/spdb.png', '浦发银行')
export const CITICIcon = makeBrandImage('/icons/brands/citic.png', '中信银行')
export const CMBCIcon = makeBrandImage('/icons/brands/cmbc.png', '民生银行')
export const CEBIcon = makeBrandImage('/icons/brands/ceb.png', '光大银行')
export const PingAnIcon = makeBrandImage('/icons/brands/pingan.png', '平安银行')
export const GDBIcon = makeBrandImage('/icons/brands/gdb.png', '广发银行')
export const HXBIcon = makeBrandImage('/icons/brands/hxb.png', '华夏银行')
export const NBCBIcon = makeBrandImage('/icons/brands/nbcb.png', '宁波银行')

// 常见消费与订阅品牌
export const MeituanIcon = makeBrandImage('/icons/brands/meituan.svg', '美团')
export const TaobaoIcon = makeBrandImage('/icons/brands/taobao.svg', '淘宝')
export const SteamIcon = makeBrandImage('/icons/brands/steam.svg', 'Steam', true)
export const NetflixIcon = makeBrandImage('/icons/brands/netflix.svg', 'Netflix')
export const SpotifyIcon = makeBrandImage('/icons/brands/spotify.svg', 'Spotify')
export const YouTubeIcon = makeBrandImage('/icons/brands/youtube.svg', 'YouTube')
export const ICloudIcon = makeBrandImage('/icons/brands/icloud.svg', 'iCloud')
export const BilibiliIcon = makeBrandImage('/icons/brands/bilibili.svg', '哔哩哔哩')
export const NeteaseMusicIcon = makeBrandImage('/icons/brands/neteasecloudmusic.svg', '网易云音乐')
export const StarbucksIcon = makeBrandImage('/icons/brands/starbucks.svg', '星巴克')
export const McDonaldsIcon = makeBrandImage('/icons/brands/mcdonalds.svg', '麦当劳')
export const KFCIcon = makeBrandImage('/icons/brands/kfc.svg', '肯德基')
export const UberIcon = makeBrandImage('/icons/brands/uber.svg', 'Uber', true)
