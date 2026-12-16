import { CareerDetail } from '@elverse/shared-ui';
export default async function Page({params}:{params:Promise<{slug:string}>}){const {slug}=await params;return <CareerDetail arm="elaccess" slug={slug} apply/>}
