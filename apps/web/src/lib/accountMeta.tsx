import {
  AlertTriangle,
  Apple,
  ArrowLeftRight,
  Baby,
  BadgeDollarSign,
  BedDouble,
  Bike,
  BookOpen,
  Building2,
  Bus,
  Camera,
  CandlestickChart,
  Car,
  Clapperboard,
  Coffee,
  Cookie,
  CreditCard,
  CupSoda,
  Droplets,
  Dumbbell,
  Flame,
  Folder,
  Footprints,
  Fuel,
  Gamepad2,
  Gem,
  Gift,
  GraduationCap,
  HandCoins,
  Home,
  Landmark,
  Laptop,
  Luggage,
  Music,
  PawPrint,
  Percent,
  Phone,
  PieChart,
  PiggyBank,
  Plane,
  Receipt,
  Repeat,
  Scale,
  Shield,
  Shirt,
  ShoppingBag,
  ShoppingCart,
  Smartphone,
  Sparkles,
  Stethoscope,
  Ticket,
  TrainFront,
  TrendingUp,
  Utensils,
  Wallet,
  Wifi,
  Wine,
  Zap,
} from 'lucide-react'
import type { Account } from '@/api/types'
import {
  ABCIcon,
  AlipayIcon,
  AmexIcon,
  ApplePayIcon,
  BOCIcon,
  BOCOMIcon,
  BilibiliIcon,
  CCBIcon,
  CEBIcon,
  CIBIcon,
  CITICIcon,
  CMBCIcon,
  CMBIcon,
  GDBIcon,
  HXBIcon,
  HuabeiIcon,
  ICBCIcon,
  ICloudIcon,
  JDIcon,
  KFCIcon,
  MastercardIcon,
  McDonaldsIcon,
  MeituanIcon,
  NBCBIcon,
  NeteaseMusicIcon,
  NetflixIcon,
  PSBCIcon,
  PayPalIcon,
  PingAnIcon,
  QQIcon,
  SPDBIcon,
  SpotifyIcon,
  StarbucksIcon,
  SteamIcon,
  TaobaoIcon,
  UberIcon,
  VisaIcon,
  WechatPayIcon,
  YouTubeIcon,
  type AccountIconComponent,
} from '@/components/BrandIcons'

export type { AccountIconComponent }
export type AccountType = 'Assets' | 'Liabilities' | 'Income' | 'Expenses' | 'Equity'


export interface AccountTypeMeta {
  label: string
  icon: AccountIconComponent
  /** 图标颜色（含 dark 模式） */
  iconClass: string
  /** 汇总条数字颜色 */
  chipClass: string
}

export const ACCOUNT_TYPE_META: Record<AccountType, AccountTypeMeta> = {
  Assets: {
    label: '资产',
    icon: Wallet,
    iconClass: 'text-sky-600 dark:text-sky-400',
    chipClass: 'text-sky-700 dark:text-sky-300',
  },
  Liabilities: {
    label: '负债',
    icon: CreditCard,
    iconClass: 'text-amber-600 dark:text-amber-400',
    chipClass: 'text-amber-700 dark:text-amber-300',
  },
  Income: {
    label: '收入',
    icon: TrendingUp,
    iconClass: 'text-emerald-600 dark:text-emerald-400',
    chipClass: 'text-emerald-700 dark:text-emerald-300',
  },
  Expenses: {
    label: '费用',
    icon: Receipt,
    iconClass: 'text-rose-600 dark:text-rose-400',
    chipClass: 'text-rose-700 dark:text-rose-300',
  },
  Equity: {
    label: '权益',
    icon: PieChart,
    iconClass: 'text-violet-600 dark:text-violet-400',
    chipClass: 'text-violet-700 dark:text-violet-300',
  },
}

const KEYWORD_ICONS: Array<[RegExp, AccountIconComponent]> = [
  // 真实企业品牌图标（支付平台 / 卡组织 / 主流银行 / 消费与订阅品牌，优先匹配）
  [/花呗|huabei/i, HuabeiIcon],
  [/支付宝|余额宝|alipay/i, AlipayIcon],
  [/微信|财付通|wxpay|wechat/i, WechatPayIcon],
  [/京东|白条|金条|jd|baitiao/i, JDIcon],
  [/qq钱包|qq支付|(?<![a-z])qq(?![a-z])/i, QQIcon],
  [/paypal/i, PayPalIcon],
  [/apple\s*pay|applepay/i, ApplePayIcon],
  [/visa/i, VisaIcon],
  [/mastercard|万事达/i, MastercardIcon],
  [/amex|american\s*express|运通/i, AmexIcon],
  [/工商银行|工行|icbc/i, ICBCIcon],
  [/招商银行|招行|cmb(?![a-z])/i, CMBIcon],
  [/建设银行|建行|ccb/i, CCBIcon],
  [/农业银行|农行|abc(?![a-z])/i, ABCIcon],
  [/中国银行|中行|boc(?![a-z])/i, BOCIcon],
  [/交通银行|交行|bocom|comm(?![a-z])/i, BOCOMIcon],
  [/邮储|邮政储蓄|psbc/i, PSBCIcon],
  [/兴业银行|兴业|cib(?![a-z])/i, CIBIcon],
  [/浦发|spdb/i, SPDBIcon],
  [/中信|citic/i, CITICIcon],
  [/民生|cmbc/i, CMBCIcon],
  [/光大|ceb(?![a-z])/i, CEBIcon],
  [/平安银行|平安|spabank|pingan/i, PingAnIcon],
  [/广发|gdb(?![a-z])/i, GDBIcon],
  [/华夏银行|华夏|hxb/i, HXBIcon],
  [/宁波银行|宁波|nbcb/i, NBCBIcon],
  [/美团|meituan/i, MeituanIcon],
  [/淘宝|天猫|taobao|tmall/i, TaobaoIcon],
  [/星巴克|starbucks/i, StarbucksIcon],
  [/麦当劳|mcdonald/i, McDonaldsIcon],
  [/肯德基|kfc/i, KFCIcon],
  [/uber|优步/i, UberIcon],
  [/steam/i, SteamIcon],
  [/netflix|奈飞/i, NetflixIcon],
  [/spotify/i, SpotifyIcon],
  [/youtube|油管/i, YouTubeIcon],
  [/icloud/i, ICloudIcon],
  [/bilibili|b站|哔哩哔哩/i, BilibiliIcon],
  [/网易云|netease/i, NeteaseMusicIcon],

  // 饮食细分优先于大类餐饮
  [/咖啡|拿铁|美式|星巴克|瑞幸|奶茶|茶饮|coffee|cafe|tea/i, Coffee],
  [/啤酒|红酒|白酒|鸡尾酒|酒吧|酒水|酒|wine|beer|alcohol|bar/i, Wine],
  [/饮料|饮品|果汁|汽水|可乐|drink|beverage/i, CupSoda],
  [/水果|果蔬|fruit/i, Apple],
  [/零食|甜品|甜点|蛋糕|面包|烘焙|点心|冰淇淋|巧克力|snack|dessert|cake|bakery|candy/i, Cookie],
  [/买菜|生鲜|蔬菜|菜场|菜市场|超市|盒马|山姆|食材|grocery|supermarket|market|produce/i, ShoppingCart],
  [/早餐|午餐|晚餐|早饭|午饭|晚饭|聚餐|宴请|外卖|美团|饿了么|食堂|小吃|宵夜|夜宵|餐饮|餐|饭|食|meal|breakfast|lunch|dinner|dining|eat|food|restaurant/i, Utensils],

  // 出行交通细分
  [/飞机|机票|航班|航空|民航|机场|airplane|flight|airline|airport/i, Plane],
  [/火车|高铁|动车|铁路|12306|train|rail|railway/i, TrainFront],
  [/公交|地铁|巴士|大巴|交通卡|bus|metro|subway|transit/i, Bus],
  [/单车|自行车|共享单车|电动车|骑行|哈啰|bike|bicycle|cycling/i, Bike],
  [/加油|油费|汽油|柴油|充电桩|fuel|gasoline|petrol/i, Fuel],
  [/打车|出租车|网约车|滴滴|顺风车|停车|过路|高速|洗车|保养|修车|汽车|交通|出行|taxi|uber|car|parking|toll|auto|transport|commute/i, Car],
  [/酒店|宾馆|民宿|住宿|旅馆|青旅|hotel|inn|hostel|lodging|stay/i, BedDouble],
  [/门票|景点|景区|公园|博物馆|展览|演出|演唱会|话剧|ticket|admission|museum/i, Ticket],
  [/旅行|旅游|度假|出游|纪念品|伴手礼|travel|trip|tour|vacation|souvenir/i, Luggage],

  // 居住与水电网络通讯
  [/水费|用水|自来水|桶装水|water/i, Droplets],
  [/燃气|天然气|煤气|供暖|暖气|取暖|gas|heating/i, Flame],
  [/电费|用电|电力|水电|electricity|electric|power|utility|utilities/i, Zap],
  [/宽带|网费|网络|光纤|wifi|internet|broadband|network/i, Wifi],
  [/话费|手机费|通讯|通信|流量|电信|联通|移动|telecom|mobile|phone/i, Phone],
  [/房租|租金|房贷|按揭|商品房|房产|住房|房屋|物业|装修|家具|家电|租房|rent|mortgage|house|home|housing|property|apartment|furniture/i, Home],

  // 购物、数码与生活个护
  [/鞋|靴|袜|shoe|shoes|sock|socks/i, Footprints],
  [/衣服|服饰|服装|衣帽|外套|裤子|裙子|内衣|clothes|clothing|apparel|shirt|fashion/i, Shirt],
  [/摄影|相机|镜头|拍照|胶卷|camera|photo|photography/i, Camera],
  [/数码|电子|电脑|笔记本|平板|耳机|键盘|鼠标|手机|digital|electronics|laptop|computer|mac|ipad|iphone|tech/i, Laptop],
  [/美妆|护肤|化妆品|面膜|口红|香水|理发|美发|美容|美甲|个护|洗护|beauty|cosmetic|skincare|haircut|salon/i, Sparkles],
  [/宠物|猫粮|狗粮|宠粮|猫|狗|pet|cat|dog|vet/i, PawPrint],
  [/母婴|宝宝|婴儿|育儿|奶粉|尿不湿|玩具|儿童|孩子|baby|kid|child|parenting/i, Baby],
  [/购物|电商|淘宝|天猫|京东|拼多多|日用|百货|生活用品|快递|邮费|买|shop|shopping|store|express|delivery|daily/i, ShoppingBag],

  // 医疗、运动、学习与娱乐
  [/医疗|医药|药店|买药|医院|看病|挂号|体检|牙科|口腔|眼科|健康|保健|药|medical|medicine|hospital|doctor|health|clinic|pharmacy|dental/i, Stethoscope],
  [/健身|运动|体育|跑步|游泳|羽毛球|篮球|足球|瑜伽|球馆|gym|fitness|sport|sports|workout/i, Dumbbell],
  [/图书|书籍|阅读|读书|杂志|文具|笔记|书|book|books|reading|stationery/i, BookOpen],
  [/教育|学费|培训|课程|网课|补习|考试|报名费|辅导|学习|education|tuition|course|training|school|study|exam/i, GraduationCap],
  [/游戏|电竞|氪金|steam|switch|ps5|xbox|game|gaming/i, Gamepad2],
  [/电影|影院|观影|影视|movie|cinema|film/i, Clapperboard],
  [/音乐|播客|歌|music|spotify/i, Music],
  [/会员|订阅|软件|云盘|云服务|vip|saas|icloud|subscribe|subscription|membership|software|cloud/i, Repeat],
  [/礼物|礼品|红包|礼金|份子钱|人情|随礼|压岁钱|送礼|捐赠|公益|gift|redpacket|hongbao|donation|charity/i, Gift],

  // 工作、税费、保险与金融费用
  [/个人所得税|个税|退税|税费|税金|纳税|印花税|关税|税|tax/i, Percent],
  [/保险|车险|医保|重疾险|意外险|寿险|社保|三险|五险|公积金|insurance|social|housefund|provident/i, Shield],
  [/考勤|迟到|扣款|罚款|违约|滞纳金|罚单|punish|fine|penalty/i, AlertTriangle],
  [/手续费|佣金|服务费|年费|利息|汇兑|汇率|转账|commission|fee|interest|exchange|transfer/i, ArrowLeftRight],

  // 资产、负债、收入与权益
  [/支付宝|微信|财付通|云闪付|移动支付|零钱|余额宝|alipay|wxpay|wechat|paypal|applepay|ewallet|ebank|pay/i, Smartphone],
  [/定期|存单|存款|大额存单|deposit|fixed/i, PiggyBank],
  [/黄金|金条|积存金|白银|贵金属|珠宝|gold|silver|bullion|gem/i, Gem],
  [/股票|基金|证券|券商|期货|债券|理财|定投|股权|投资|分红|股息|收益|stock|fund|etf|invest|investment|bond|broker|dividend|crypto|btc|eth/i, CandlestickChart],
  [/信用卡|贷记卡|花呗|借呗|白条|金条|月付|贷款|借款|欠款|creditcard|credit|huabei|baitiao|jd|loan|debt/i, CreditCard],
  [/应收|借出|代付|报销|垫付|押金|receivable|reimburse|lend/i, HandCoins],
  [/政府|补贴|补助|gov|government|subsidy/i, Building2],
  [/工资|薪资|薪水|月薪|底薪|奖金|年终奖|绩效|提成|津贴|兼职|副业|稿费|劳务|工作收入|salary|wage|payroll|bonus|allowance|freelance/i, BadgeDollarSign],
  [/工商|建设|农业|中国银行|招商|邮储|兴业|浦发|中信|民生|光大|平安|华夏|广发|宁波|储蓄|银行|活期|icbc|ccb|abc|boc|cmb|bank|checking|savings/i, Landmark],
  [/现金|钱包|零花钱|备用金|cash|wallet/i, Wallet],
  [/期初|开户|初始|结转|平账|opening|balance|retained/i, Scale],
]

/** 按账户段名推断图标；多段路径按“末段优先、逐级向上回退”匹配，分组节点用文件夹。 */
export function accountIcon(name: string, type: AccountType, isGroup: boolean): AccountIconComponent {
  if (isGroup) return Folder
  const segments = name.split(':').map((s) => s.trim()).filter(Boolean)
  for (let i = segments.length - 1; i >= 0; i--) {
    const seg = segments[i]
    for (const [re, icon] of KEYWORD_ICONS) {
      if (re.test(seg)) return icon
    }
  }
  for (const [re, icon] of KEYWORD_ICONS) {
    if (re.test(name)) return icon
  }
  return ACCOUNT_TYPE_META[type].icon
}

/** 账户的币种列表（去重、保序）：优先 commodities，否则按逗号拆分 currency。 */
export function accountCurrencies(a: Account): string[] {
  const list = (a.commodities ?? []).map((c) => c.currency).filter(Boolean)
  if (list.length === 0 && a.currency) {
    list.push(...a.currency.split(/[,，]/).map((s) => s.trim()).filter(Boolean))
  }
  return Array.from(new Set(list))
}

/** 数值格式化：千分位 + 最多 2 位小数。 */
export function formatNumber(n: number): string {
  return n.toLocaleString('zh-CN', { maximumFractionDigits: 2 })
}