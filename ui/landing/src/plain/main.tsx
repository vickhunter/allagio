import { mount } from '@/overnight/mount'
import { plainPages } from './copy'
import { PlainDocument } from './PlainDocument'

const name = document.documentElement.dataset.plainPage
const page = plainPages.find((candidate) => candidate.name === name)
if (page) mount(page.name, <PlainDocument page={page} />)
