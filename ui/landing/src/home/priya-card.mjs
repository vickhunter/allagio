// Static illustrative card for the paste slot before a real post is drawn.
// It never carries an apply URL or a call to action, and it is not a placement.
// D-161's real-post feed mounts below this slot; it does not replace it.

const post = {
  author: 'Priya',
  handle: 'priya_ships',
  body: 'Shipped the new CI pipeline today. Build time went from 14 minutes to 4 — the trick was caching the dependency graph.',
  offerName: 'Acme Deploy',
  offerLine: 'Sponsored · Acme Deploy — deploy previews in one click, from $0',
}

const copy = {
  en: {
    label: 'Example',
    negotiation: 'Agent negotiation',
    partnership: 'Partnership',
    partnershipValue: 'Affiliate',
    terms: 'Terms',
    termsValue: '20% recurring on paid plans',
    parties: 'Parties',
    partyMaker: 'Maker agent',
    partyPublisher: 'Publisher agent',
    offerStep: 'Maker agent offers 15%',
    counterStep: 'Publisher agent counters 20%',
    agreed: 'Agreed',
    approved: 'You approved',
    live: 'Live · tracked link',
    viewOnX: 'View on X',
    imageAlt: 'Image from this post',
    offerBlurb: 'Deploy previews in one click',
  },
  es: {
    label: 'Ejemplo',
    negotiation: 'Negociación del agente',
    partnership: 'Tipo de acuerdo',
    partnershipValue: 'Afiliado',
    terms: 'Condiciones',
    termsValue: '20 % recurrente en planes de pago',
    parties: 'Partes',
    partyMaker: 'Agente del maker',
    partyPublisher: 'Agente del publisher',
    offerStep: 'El agente del maker ofrece 15 %',
    counterStep: 'El agente del publisher contraofrece 20 %',
    agreed: 'Acordado',
    approved: 'Tú lo aprobaste',
    live: 'En vivo · enlace con seguimiento',
    viewOnX: 'Ver en X',
    imageAlt: 'Imagen de esta publicación',
    offerBlurb: 'Despliega las vistas previas con un clic',
  },
  fr: {
    label: 'Exemple',
    negotiation: 'Négociation de l’agent',
    partnership: 'Type d’accord',
    partnershipValue: 'Affiliation',
    terms: 'Conditions',
    termsValue: '20 % récurrents sur les forfaits payants',
    parties: 'Parties',
    partyMaker: 'Agent du maker',
    partyPublisher: 'Agent du publisher',
    offerStep: 'L’agent du maker propose 15 %',
    counterStep: 'L’agent du publisher contre-propose 20 %',
    agreed: 'Convenu',
    approved: 'Vous avez approuvé',
    live: 'En ligne · lien suivi',
    viewOnX: 'Voir sur X',
    imageAlt: 'Image de cette publication',
    offerBlurb: 'Déployez des aperçus en un clic',
  },
  hi: {
    label: 'उदाहरण',
    negotiation: 'एजेंट की बातचीत',
    partnership: 'समझौते का प्रकार',
    partnershipValue: 'एफिलिएट',
    terms: 'शर्तें',
    termsValue: 'सशुल्क प्लान पर 20% आवर्ती',
    parties: 'पक्ष',
    partyMaker: 'मेकर एजेंट',
    partyPublisher: 'पब्लिशर एजेंट',
    offerStep: 'मेकर एजेंट 15% की पेशकश करता है',
    counterStep: 'पब्लिशर एजेंट 20% का जवाब देता है',
    agreed: 'सहमति',
    approved: 'आपने मंज़ूरी दी',
    live: 'लाइव · ट्रैक किया लिंक',
    viewOnX: 'X पर देखें',
    imageAlt: 'इस पोस्ट की छवि',
    offerBlurb: 'एक क्लिक में प्रीव्यू डिप्लॉय करें',
  },
  zh: {
    label: '示例',
    negotiation: '代理协商',
    partnership: '合作类型',
    partnershipValue: '联盟推广',
    terms: '条款',
    termsValue: '付费方案 20% 持续分成',
    parties: '双方',
    partyMaker: '品牌方代理',
    partyPublisher: '发布者代理',
    offerStep: '品牌方代理提出 15%',
    counterStep: '发布者代理还价 20%',
    agreed: '已达成',
    approved: '你已批准',
    live: '已上线 · 追踪链接',
    viewOnX: '在 X 上查看',
    imageAlt: '这篇帖子中的图片',
    offerBlurb: '一键部署预览',
  },
}

export const examplePost = post

export function exampleCopy(lang) {
  return copy[lang] || copy.en
}

export function exampleLocales() {
  return copy
}
