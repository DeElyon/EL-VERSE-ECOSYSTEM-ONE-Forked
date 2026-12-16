'use client';

import { useState } from 'react';
const api=process.env.NEXT_PUBLIC_API_URL||'http://localhost:10000';
export function CoursePurchaseButton({courseId,price}:{courseId:string;price:number}){
 const [busy,setBusy]=useState(false);const [error,setError]=useState('');
 async function checkout(){setBusy(true);setError('');try{const coupon=localStorage.getItem('elites_coupon')||'';const paid=price>0;const response=await fetch(`${api}${paid?'/v1/elites/payments/initialize':`/v1/elites/learn/courses/${courseId}/enroll`}`,{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},body:JSON.stringify(paid?{purpose:'course',relatedId:courseId,...(coupon?{coupon}:{})}:{})});const text=await response.text();let result:any={};try{result=JSON.parse(text)}catch{}if(!response.ok){if(response.status===401){const next=window.location.pathname;window.location.assign(`/login?next=${encodeURIComponent(next)}`);return}throw new Error(result.error||text||'Enrollment could not be completed.')}if(paid){if(!result.authorization_url)throw new Error('Paystack did not return a checkout link.');window.location.assign(result.authorization_url)}else{window.location.assign(`/learn/courses/${courseId}`)}}catch(e){setError(e instanceof Error?e.message:'Enrollment could not be completed.');setBusy(false)}}
 return <div><button className="el-course-enroll" type="button" onClick={checkout} disabled={busy}>{busy?'Working…':price>0?'Enroll with Paystack':'Enroll for free'} <span>↗</span></button>{error&&<p className="el-auth-error" role="alert">{error}</p>}</div>
}
