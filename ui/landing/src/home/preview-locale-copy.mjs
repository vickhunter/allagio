import { buildPreviewCopy } from './preview-section.mjs'

export const previewCopyByLocale = {
  es: buildPreviewCopy({
    pastePlaceholder: 'Pega el enlace de una publicación pública',
    previewSection: {
      kicker: 'Sobre tu publicación',
      heading: 'Previsualiza una colocación patrocinada',
      lead: 'Pega el enlace de una publicación pública para verla como la verán tus lectores.',
      disclosure: 'Esto es una vista previa. Allagio está en modo de prueba y no mueve dinero.',
    },
    showcase: {
      tabsLabel: 'Canales',
      slotNote: 'Tu agente elige la oferta. Tú la apruebas antes de que aparezca en la publicación.',
      emptyPrompt: 'Pega un enlace arriba para ver tu publicación aquí',
      unsupported: 'Este canal aún no se puede leer.',
      unsupportedNext: 'Pega una publicación pública de X, YouTube, un boletín, una bitácora o un pódcast.',
      mismatchX: 'Parece una publicación de X. Abre la pestaña X para previsualizarla.',
      mismatchYouTube: 'Parece un vídeo de YouTube. Abre la pestaña YouTube para previsualizarlo.',
      mismatchPage: 'Parece una página web. Abre la pestaña Boletín, Bitácora o Pódcast para previsualizarla.',
      platformNames: { newsletter: 'Boletín', blog: 'Bitácora', podcast: 'Pódcast' },
    },
  }),
  fr: buildPreviewCopy({
    pastePlaceholder: 'Collez le lien d’une publication publique',
    previewSection: {
      kicker: 'Sur votre publication',
      heading: 'Prévisualisez un placement sponsorisé',
      lead: 'Collez le lien d’une publication publique pour la voir comme vos lecteurs la verront.',
      disclosure: 'Ceci est un aperçu. Allagio est en mode test et ne déplace aucun argent.',
    },
    showcase: {
      tabsLabel: 'Canaux',
      slotNote: 'Votre agent choisit l’offre. Vous l’approuvez avant qu’elle apparaisse sur la publication.',
      emptyPrompt: 'Collez un lien ci-dessus pour voir votre publication ici',
      unsupported: 'Ce canal ne peut pas encore être lu.',
      unsupportedNext: 'Collez une publication publique de X, de YouTube, d’une infolettre, d’une blogue ou d’un balado.',
      mismatchX: 'Cela ressemble à une publication X. Ouvrez l’onglet X pour la prévisualiser.',
      mismatchYouTube: 'Cela ressemble à une vidéo YouTube. Ouvrez l’onglet YouTube pour la prévisualiser.',
      mismatchPage: 'Cela ressemble à une page web. Ouvrez l’onglet Infolettre, Blogue ou Balado pour la prévisualiser.',
      platformNames: { newsletter: 'Infolettre', blog: 'Blogue', podcast: 'Balado' },
    },
  }),
  hi: buildPreviewCopy({
    pastePlaceholder: 'सार्वजनिक पोस्ट का लिंक चिपकाएँ',
    previewSection: {
      kicker: 'आपकी पोस्ट पर',
      heading: 'प्रायोजित प्लेसमेंट का पूर्वावलोकन करें',
      lead: 'सार्वजनिक पोस्ट का लिंक चिपकाएँ, ताकि आप उसे वैसे देख सकें जैसे आपके पाठक देखेंगे।',
      disclosure: 'यह एक पूर्वावलोकन है। Allagio टेस्ट मोड में है और कोई पैसा नहीं चलाता।',
    },
    showcase: {
      tabsLabel: 'चैनल',
      slotNote: 'आपका एजेंट ऑफ़र चुनता है। पोस्ट पर लगाने से पहले आप उसे मंज़ूर करते हैं।',
      emptyPrompt: 'अपनी पोस्ट यहाँ देखने के लिए ऊपर एक लिंक चिपकाएँ',
      unsupported: 'इस चैनल को अभी पढ़ा नहीं जा सकता।',
      unsupportedNext: 'X, YouTube, न्यूज़लेटर, ब्लॉग या पॉडकास्ट से सार्वजनिक पोस्ट चिपकाएँ।',
      mismatchX: 'यह X पोस्ट लगती है। इसे पूर्वावलोकन करने के लिए X टैब खोलें।',
      mismatchYouTube: 'यह YouTube वीडियो लगता है। इसे पूर्वावलोकन करने के लिए YouTube टैब खोलें।',
      mismatchPage: 'यह एक वेब पेज लगता है। इसे पूर्वावलोकन करने के लिए न्यूज़लेटर, ब्लॉग या पॉडकास्ट टैब खोलें।',
      platformNames: { newsletter: 'न्यूज़लेटर', blog: 'ब्लॉग', podcast: 'पॉडकास्ट' },
    },
  }),
  zh: buildPreviewCopy({
    pastePlaceholder: '粘贴公开帖子的链接',
    previewSection: {
      kicker: '在你的帖子上',
      heading: '预览赞助投放',
      lead: '粘贴一条公开帖子的链接，按读者看到的样子预览。',
      disclosure: '这是预览。Allagio 处于测试模式，不会转移任何资金。',
    },
    showcase: {
      tabsLabel: '频道',
      slotNote: '你的代理选择报价。发布到帖子前由你批准。',
      emptyPrompt: '在上方粘贴链接，在这里查看你的帖子',
      unsupported: '此频道暂时无法读取。',
      unsupportedNext: '粘贴来自 X、YouTube、通讯、博客或播客的公开帖子。',
      mismatchX: '这看起来像一篇 X 帖子。请打开 X 标签页预览。',
      mismatchYouTube: '这看起来像一个 YouTube 视频。请打开 YouTube 标签页预览。',
      mismatchPage: '这看起来像一个网页。请打开“通讯”、“博客”或“播客”标签页预览。',
      platformNames: { newsletter: '通讯', blog: '博客', podcast: '播客' },
    },
  }),
}
