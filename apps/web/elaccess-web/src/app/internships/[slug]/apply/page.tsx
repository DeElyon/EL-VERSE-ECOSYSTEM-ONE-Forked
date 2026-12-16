import { notFound } from 'next/navigation';
import { InternshipApplyForm } from '../apply-form';
const api=process.env.NEXT_PUBLIC_API_URL||'http://localhost:10000';
async function getListing(slug:string){if(!api)return null;try{const r=await fetch(`${api}/v1/elaccess/internships/${encodeURIComponent(slug)}`,{next:{revalidate:60}});if(!r.ok)return null;return await r.json()}catch{return null}}
export default async function ApplyPage({params}:{params:Promise<{slug:string}>}){const {slug}=await params;const item=await getListing(slug);if(!item)return notFound();return <InternshipApplyForm id={item.id} slug={slug} title={item.title}/>}
